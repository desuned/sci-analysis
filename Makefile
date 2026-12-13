include makefiles/build.mk
include makefiles/docker.mk
include makefiles/postgres.mk
include makefiles/help.mk
include makefiles/logs.mk
include makefiles/migration.mk
include makefiles/test.mk
include makefiles/vars.mk

.DEFAULT_GOAL := help