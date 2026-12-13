package fs

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
)

// ==================== Самые низкоуровневые ====================

// Rm удаляет файл или пустую директорию по указанному пути.
func Rm(path string) error {
	return os.Remove(path)
}

// Mv перемещает from в to.
// Если целевой путь существует и является файлом, он будет заменён.
// Если целевой путь – директория, возвращается ошибка.
// При перемещении между разными файловыми системами выполняется fallback-копирование с последующим удалением источника.
func Mv(from, to string) error {
	// Проверяем, не является ли to существующей директорией
	if info, err := os.Stat(to); err == nil {
		if info.IsDir() {
			return fmt.Errorf("невозможно переместить: %q является директорией", to)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("ошибка проверки целевого пути %q: %w", to, err)
	}

	// Создаём родительские директории для to
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return fmt.Errorf("не удалось создать родительские директории для %q: %w", to, err)
	}

	// Пытаемся переименовать
	if err := os.Rename(from, to); err != nil {
		// Перемещаем копированием
		return mvFallback(from, to, err)
	}

	return nil
}

// mvFallback выполняет копирование с удалением источника при ошибке cross-device.
func mvFallback(from, to string, renameErr error) error {
	if !strings.Contains(renameErr.Error(), "cross-device") && !strings.Contains(renameErr.Error(), "invalid cross-device link") {
		return fmt.Errorf("ошибка перемещения %q -> %q: %w", from, to, renameErr)
	}

	if cpErr := Cp(from, to); cpErr != nil {
		return fmt.Errorf("копирование не удалось: %w", cpErr)
	}

	if rmErr := os.Remove(from); rmErr != nil {
		return fmt.Errorf("источник скопирован, но не удалось удалить оригинал %q: %w", from, rmErr)
	}

	return nil
}

// Cp копирует содержимое файла src в файл dst.
// Если src и dst указывают на один и тот же файл, возвращается nil.
// Родительские директории для dst создаются автоматически.
// Копируются права доступа источника; данные синхронизируются до замены dst.
// При ошибке dst остаётся без изменений.
func Cp(src, dst string) error {
	source, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("ошибка открытия исходного файла: %w", err)
	}
	sourceClosed := false
	defer func() {
		if !sourceClosed {
			_ = source.Close()
		}
	}()

	sourceStat, err := source.Stat()
	if err != nil {
		return fmt.Errorf("ошибка получения статистики исходного файла %q: %w", src, err)
	}
	if !sourceStat.Mode().IsRegular() {
		return fmt.Errorf("исходный путь %q не является обычным файлом", src)
	}

	destinationStat, err := os.Lstat(dst)
	destinationExists := err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("ошибка проверки целевого пути %q: %w", dst, err)
	}
	if destinationExists && destinationStat.IsDir() {
		return fmt.Errorf("целевой путь %q является директорией", dst)
	}
	if destinationExists {
		followedDestinationStat, statErr := os.Stat(dst)
		if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
			return fmt.Errorf("ошибка получения статистики целевого пути %q: %w", dst, statErr)
		}
		if statErr == nil && os.SameFile(sourceStat, followedDestinationStat) {
			return nil
		}
	}

	if err = os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return fmt.Errorf("ошибка создания директории для %q: %w", dst, err)
	}

	temporary, err := os.CreateTemp(filepath.Dir(dst), "."+filepath.Base(dst)+".tmp-*")
	if err != nil {
		return fmt.Errorf("ошибка создания временного файла для %q: %w", dst, err)
	}
	temporaryName := temporary.Name()
	temporaryClosed := false
	committed := false
	defer func() {
		if !temporaryClosed {
			_ = temporary.Close()
		}
		if !committed {
			_ = os.Remove(temporaryName)
		}
	}()

	if _, err = io.Copy(temporary, source); err != nil {
		return fmt.Errorf("ошибка копирования файла: %w", err)
	}
	if err = source.Close(); err != nil {
		sourceClosed = true
		return fmt.Errorf("ошибка закрытия исходного файла %q: %w", src, err)
	}
	sourceClosed = true

	if err = temporary.Chmod(sourceStat.Mode().Perm()); err != nil {
		return fmt.Errorf("ошибка установки прав временного файла для %q: %w", dst, err)
	}
	if err = temporary.Sync(); err != nil {
		return fmt.Errorf("ошибка синхронизации временного файла для %q: %w", dst, err)
	}
	if err = temporary.Close(); err != nil {
		return fmt.Errorf("ошибка закрытия временного файла для %q: %w", dst, err)
	}
	temporaryClosed = true

	if runtime.GOOS == "windows" && destinationExists {
		return fmt.Errorf("невозможно безопасно заменить существующий файл %q в Windows", dst)
	}
	if err = os.Rename(temporaryName, dst); err != nil {
		return fmt.Errorf("ошибка замены целевого файла %q: %w", dst, err)
	}
	committed = true
	return nil
}

// ReadFile возвращает строковое представление данных из filename.
func ReadFile(filename string) (string, error) {
	bytes, err := os.ReadFile(filename)
	if err != nil {
		return "", err
	}
	return string(bytes), err
}

// ==================== Mk ====================

// MkRequiredDirs создаёт все переданные директории (включая родителей), если они ещё не существуют.
// При возникновении ошибок продолжает создание оставшихся и возвращает сводную ошибку.
func MkRequiredDirs(dirs []string) error {
	var errs []error
	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			errs = append(errs, fmt.Errorf("ошибка создания %q: %w", dir, err))
		}
	}

	return errors.Join(errs...)
}

// MkDirIfNotExists создаёт директорию path (и все родительские), если она не существует.
func MkDirIfNotExists(path string) error {
	return os.MkdirAll(path, 0o755)
}

// MkWithMod создаёт новый файл по пути path с указанными правами mode.
// Если файл уже существует, возвращает ошибку os.ErrExist.
// В случае успеха возвращает открытый файл (вызывающая сторона должна закрыть его).
// При ошибке после создания (например, при chmod) файл удаляется.
func MkWithMod(path string, mode os.FileMode) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}

	if IsExists(path) {
		return nil, os.ErrExist
	}

	return os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_RDWR, mode)
}

// MkFileIfNotExists создаёт файл filename если он пустой
// или не существует с инициализирующими данными из initData.
func MkFileIfNotExists(filename string, initData []byte, perm os.FileMode) error {
	bytes, err := os.ReadFile(filename)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return AtomicWriteFile(filename, initData, perm)
		}
		return err
	}

	if string(bytes) == "" {
		return AtomicWriteFile(filename, initData, perm)
	}

	return nil
}

type FileData struct {
	Filename string
	InitData []byte
	Perm     os.FileMode
}

// MkFilesIfNotExists создаёт файлы files если они не существует
// с инициализирующими данными из initData.
// Если возникает ошибка при создании файла,
// возвращает первую ошибку и прекращает создание.
func MkFilesIfNotExists(files []FileData) error {
	for _, file := range files {
		if err := MkFileIfNotExists(file.Filename, file.InitData, file.Perm); err != nil {
			return err
		}
	}
	return nil
}

// ==================== Is ====================

// IsFileReadable проверяет можно ли прочитать bytes первых байт из файла по пути path.
// Если передан bytes < 0, он будет установлен в 0.
func IsFileReadable(path string, bytes int) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()

	if bytes < 0 {
		bytes = 0
	}

	buffer := make([]byte, bytes)
	_, err = io.ReadFull(file, buffer)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return err
	}

	return nil
}

// IsExists проверяет, существует ли путь.
func IsExists(path string) bool {
	_, err := os.Stat(path)
	if err == nil {
		return true
	}

	return !errors.Is(err, os.ErrNotExist)
}

// IsSameFile проверяет, указывают ли пути на один файл.
func IsSameFile(path1, path2 string) bool {
	fi1, err := os.Stat(path1)
	if err != nil {
		return false
	}

	fi2, err := os.Stat(path2)
	if err != nil {
		return false
	}

	return os.SameFile(fi1, fi2)
}

// ==================== Atomic ====================

// AtomicCp копирует файл src во временную директорию, а затем атомарно перемещает в dst.
func AtomicCp(src, dst string) (string, error) {
	tempDir, err := os.MkdirTemp(os.TempDir(), "")
	if err != nil {
		return "", fmt.Errorf("ошибка создания временной директории: %w", err)
	}
	defer os.RemoveAll(tempDir)

	// Копирование в temp директорию
	tempPath := filepath.Join(tempDir, filepath.Base(src))
	if err = Cp(src, tempPath); err != nil {
		return "", fmt.Errorf("ошибка копирования во временную директорию: %s to %s: %w", filepath.Base(src), tempPath, err)
	}

	// Атомарное перемещение
	if err = Mv(tempPath, dst); err != nil {
		return "", fmt.Errorf("ошибка перемещения: %s to %s: %w", tempPath, dst, err)
	}

	return dst, nil
}

// AtomicWriteFile записывает данные из data с правами perm во временный файл, а затем атомарно перемещает его в filename.
func AtomicWriteFile(filename string, data []byte, perm os.FileMode) error {
	// Создаём родительские для filename пути, если они не существуют
	targetDir := filepath.Dir(filename)
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return err
	}

	// Создаём директорию для временных директорий
	const forTempDir = "./tmp"
	err := MkDirIfNotExists(forTempDir)
	if err != nil {
		return err
	}

	// Создаём временную директорию
	tempDir, err := os.MkdirTemp(forTempDir, "")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tempDir)

	// Пишем во временный файл данные из data
	tempFilename := filepath.Join(tempDir, filepath.Base(filename))
	if err = os.WriteFile(tempFilename, data, perm); err != nil {
		return err
	}

	// Атомарно перемещает файл из временной директории по выходному (filename) пути
	return Mv(tempFilename, filename)
}

// ==================== JSON ====================

// MarshalWrite перезаписывает файл filename данными из data в JSON с правами perm.
func MarshalWrite[T any](filename string, data *T, perm os.FileMode) error {
	bytes, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}

	return AtomicWriteFile(filename, bytes, perm)
}

// MarshalUnmarshal переносит поля из in в out через JSON: маршалит in,
// затем анмаршалит в out. Поля out, отсутствующие в in, остаются без изменений.
func MarshalUnmarshal[TF any, TS any](in *TF, out *TS) error {
	bytes, err := json.Marshal(in)
	if err != nil {
		return err
	}

	if err = json.Unmarshal(bytes, out); err != nil {
		return err
	}

	return nil
}

// ReadUnmarshal читает файл filename и десериализует данные в unmarshalTo.
func ReadUnmarshal[T any](filename string, unmarshalTo *T) error {
	bytes, err := os.ReadFile(filename)
	if err != nil {
		return err
	}

	if err = json.Unmarshal(bytes, unmarshalTo); err != nil {
		return err
	}

	return nil
}

// ==================== Rm ====================

// RmFilesWithPrefixSuffix удаляет файлы находящихся в dir и всех его поддиректориях,
// начинающихся с prefix и оканчивающихся suffix (оставить пустыми чтобы не учитывать),
// исключая файлы из excludeDirs.
func RmFilesWithPrefixSuffix(dir, prefix, suffix string, excludeDirs []string) error {
	// Берём снимок файлов директории имеющих префикс
	snapshot, err := TakeSnapshot(dir, prefix, suffix, excludeDirs)
	if err != nil {
		return fmt.Errorf("ошибка получения снимка директории %s: %w", dir, err)
	}

	// Удаляем файлы
	for _, file := range snapshot {
		if err = Rm(file); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("ошибка удаления файла %s, %w", file, err)
		}
	}

	return nil
}

// RmFiles удаляет все файлы или директории (пустые) указанные в files.
func RmFiles(files []string) error {
	for _, file := range files {
		if err := Rm(file); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("ошибка удаления файла %s, %w", file, err)
		}
	}
	return nil
}

// ==================== Snapshot ====================

// TakeSnapshot возвращает слайс строк с абсолютными путями файлов,
// находящихся в dir и всех его поддиректориях,
// начинающихся с prefix и оканчивающихся suffix
// (оставить пустыми чтобы не учитывать), исключая файлы из excludeDir.
func TakeSnapshot(dir, prefix, suffix string, excludeDirs []string) ([]string, error) {
	// Проверяет что передан не пустой dir, иначе abs вернёт текущую директорию и
	// если это использовать в связке в Rm() самоликвидирует половину проекта
	if strings.TrimSpace(dir) == "" {
		return nil, nil
	}

	absDir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}

	// Вычисляем абсолютный путь исключаемых директорий один раз,
	// чтобы корректно сравнивать полные пути, а не только последний компонент.
	var absExcludeDirs []string
	var errs []error
	for _, excludeDir := range excludeDirs {
		if strings.TrimSpace(excludeDir) == "" {
			continue
		}

		absExcludeDir, err := filepath.Abs(excludeDir)
		if err != nil {
			errs = append(errs, err)
		}
		absExcludeDirs = append(absExcludeDirs, absExcludeDir)
	}

	// Возвращаем общую ошибку, если возникли ошибки получения абсолютных путей
	if err = errors.Join(errs...); err != nil {
		return nil, err
	}

	var res []string

	// Рекурсивно проходимся по входной директории в поисках файлов
	err = filepath.WalkDir(absDir, func(path string, de fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if de.IsDir() && slices.Contains(absExcludeDirs, path) {
			return filepath.SkipDir
		}

		fi, err := os.Lstat(path)
		if err != nil {
			return nil //nolint:nilerr // намеренно пропускаем недоступные файлы
		}

		if fi.IsDir() {
			return nil
		}

		base := filepath.Base(path)
		if strings.HasPrefix(base, prefix) && strings.HasSuffix(base, suffix) {
			res = append(res, path)
		}

		return nil
	})

	// Сортировка по возрастанию названия файла
	sort.Slice(res, func(i, j int) bool {
		return res[i] < res[j]
	})

	return res, err
}
