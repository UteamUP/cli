#!/bin/sh
# Authenticode signature with a trusted time stamp for one Windows program, called by GoReleaser
# after each build. The certificate key stays in its hardware token or signing service (PKCS#11).
set -eu

[ "$2" = windows ] || exit 0
if [ -z "${UTEAMUP_AGENT_SIGNING:-}" ]; then
    echo "not signed: UTEAMUP_AGENT_SIGNING is off"
    exit 0
fi

osslsigncode sign \
    -pkcs11module "${WINDOWS_SIGN_PKCS11_MODULE:?PKCS#11 module of the signing token}" \
    -pkcs11cert "${WINDOWS_SIGN_CERT:?PKCS#11 URI of the certificate}" \
    -key "${WINDOWS_SIGN_KEY:?PKCS#11 URI of the key}" \
    -readpass "${WINDOWS_SIGN_PIN_FILE:?file with the token PIN}" \
    -h sha256 -n "UteamUP CLI" -i https://www.uteamup.com \
    -ts "${WINDOWS_SIGN_TIMESTAMP_URL:?RFC 3161 time stamp address}" \
    -in "$1" -out "$1.signed"
mv "$1.signed" "$1"
