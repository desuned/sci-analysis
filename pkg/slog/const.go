package slog

const (
	ColorReset             = Color(0)
	TextColorBlack         = Color(30)
	TextColorRed           = Color(31)
	TextColorGreen         = Color(32)
	TextColorYellow        = Color(33)
	TextColorBlue          = Color(34)
	TextColorMagenta       = Color(35)
	TextColorCyan          = Color(36)
	TextColorWhite         = Color(37)
	TextColorGray          = Color(90)
	TextColorBrightRed     = Color(91)
	TextColorBrightGreen   = Color(92)
	TextColorBrightYellow  = Color(93)
	TextColorBrightBlue    = Color(94)
	TextColorBrightMagenta = Color(95)
	TextColorBrightCyan    = Color(96)
	TextColorBrightWhite   = Color(97)

	BgColorReset   = Color(49)
	BgColorBlack   = Color(40)
	BgColorRed     = Color(41)
	BgColorGreen   = Color(42)
	BgColorYellow  = Color(43)
	BgColorBlue    = Color(44)
	BgColorMagenta = Color(45)
	BgColorCyan    = Color(46)
	BgColorWhite   = Color(47)

	RussianLang = Language("ru")
	EnglishLang = Language("en")

	TextType = "text"
	JSONType = "json"
)
