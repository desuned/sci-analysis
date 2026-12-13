.PHONY: help

# Показать список целей
help:
	@awk ' \
		/^#/ { \
			if (!in_block) { comment = substr($$0, 3); in_block = 1 } \
			next \
		} \
		/^\.PHONY/ { next } \
		/^[a-zA-Z0-9_-]+:([^=]|$$)/ { \
			if (comment != "") { \
				split($$0, a, ":"); \
				printf "  %-22s %s\n", a[1], comment \
			} \
			comment = ""; in_block = 0; next \
		} \
		{ comment = ""; in_block = 0 }' $(MAKEFILE_LIST)