######################################
#### - do not edit this section - ####

# save system vars
VARS_OLD := $(.VARIABLES)

# CI-provided vars (GitLab CI exports these automatically; the defaults are
# what you get locally). `just new` rewrites CI_PROJECT_NAME.
CI_REGISTRY          ?= ghcr.io
CI_PROJECT_NAMESPACE ?= pivotkernel
CI_PROJECT_NAME      ?= gothend
CI_COMMIT_REF_NAME   ?= main
CI_ENVIRONMENT_NAME  ?= main

# image and tag
TAG=$(CI_COMMIT_REF_NAME)
IMG=$(CI_REGISTRY)/$(CI_PROJECT_NAMESPACE)/$(CI_PROJECT_NAME)

COMPOSE_PROJECT_NAME ?=$(CI_PROJECT_NAME)

APP_ENV=development
APP_PORT=3000
