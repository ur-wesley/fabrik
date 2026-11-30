#!/usr/bin/env bash
# Copyright (c) 2018-Present Lea Anthony
# SPDX-License-Identifier: MIT

# Fail script on any error
set -euxo pipefail

# Define variables
APP_DIR="${APP_NAME}.AppDir"

# Create AppDir structure
mkdir -p "${APP_DIR}/usr/bin"
cp -r "${APP_BINARY}" "${APP_DIR}/usr/bin/"
RTK_SIDECAR="$(dirname "${APP_BINARY}")/rtk"
if [ -f "${RTK_SIDECAR}" ]; then
    cp "${RTK_SIDECAR}" "${APP_DIR}/usr/bin/rtk"
    chmod +x "${APP_DIR}/usr/bin/rtk"
fi
cp "${ICON_PATH}" "${APP_DIR}/"
cp "${DESKTOP_FILE}" "${APP_DIR}/"

if [[ $(uname -m) == *x86_64* ]]; then
    # Download linuxdeploy and make it executable
    wget -q -4 -N https://github.com/linuxdeploy/linuxdeploy/releases/download/continuous/linuxdeploy-x86_64.AppImage
    chmod +x linuxdeploy-x86_64.AppImage

    # Run linuxdeploy to bundle the application
    ./linuxdeploy-x86_64.AppImage --appdir "${APP_DIR}" --output appimage
else
    # Download linuxdeploy and make it executable (arm64)
    wget -q -4 -N https://github.com/linuxdeploy/linuxdeploy/releases/download/continuous/linuxdeploy-aarch64.AppImage
    chmod +x linuxdeploy-aarch64.AppImage

    # Run linuxdeploy to bundle the application (arm64)
    ./linuxdeploy-aarch64.AppImage --appdir "${APP_DIR}" --output appimage
fi

# Rename the generated AppImage
shopt -s nullglob
appimages=( "${APP_NAME}"*.AppImage )
if [ "${#appimages[@]}" -eq 0 ]; then
    echo "error: no AppImage produced matching ${APP_NAME}*.AppImage" >&2
    exit 1
fi
mv -f "${appimages[0]}" "${APP_NAME}.AppImage"

