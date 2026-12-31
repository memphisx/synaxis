#!/usr/bin/env bash
# Build from the Android SDK without downloading a Gradle distribution or plugins.
set -euo pipefail
cd "$(dirname "$0")/.."
tag=${1:?usage: scripts/package-android.sh vMAJOR.MINOR.PATCH [output-directory]}
out=${2:-.cache/release}
if [[ $tag != --check-only ]]; then
  : "${ANDROID_KEYSTORE_BASE64:?Missing ANDROID_KEYSTORE_BASE64 repository secret}"
  : "${ANDROID_KEYSTORE_PASSWORD:?Missing ANDROID_KEYSTORE_PASSWORD repository secret}"
elif [[ $# != 1 ]]; then
  echo "Check-only mode cannot export an APK" >&2
  exit 1
fi
sdk=${ANDROID_HOME:-${ANDROID_SDK_ROOT:-}}
tools="$sdk/build-tools/36.0.0"
jar="$sdk/platforms/android-36/android.jar"
if [[ ! -x "$tools/aapt2" || ! -f "$jar" ]]; then
  echo "Set ANDROID_HOME and install platforms;android-36 and build-tools;36.0.0" >&2
  exit 1
fi
version=$tag
if [[ $tag == --check-only ]]; then version=v0.0.0; fi
if [[ ! $version =~ ^v(0|[1-9][0-9]{0,3})\.(0|[1-9][0-9]{0,2})\.(0|[1-9][0-9]{0,2})$ ]]; then
  echo "Invalid Android release version" >&2
  exit 1
fi
code=$((BASH_REMATCH[1]*1000000+BASH_REMATCH[2]*1000+BASH_REMATCH[3]+1))
if ((code>2100000000)); then echo "Android version code overflow" >&2; exit 1; fi
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
tmp=$(cd "$tmp" && pwd -P)
if [[ $tag != --check-only ]]; then
  printf '%s' "$ANDROID_KEYSTORE_BASE64" | openssl base64 -d -A > "$tmp/key.p12"
  unset ANDROID_KEYSTORE_BASE64
  keytool -exportcert -keystore "$tmp/key.p12" -storetype PKCS12 -alias synaxis \
    -storepass:env ANDROID_KEYSTORE_PASSWORD -file "$tmp/cert.der"
fi
mkdir -p "$tmp/res/drawable-nodpi" "$tmp/classes" "$tmp/test"
cp web/public/icon-512.png "$tmp/res/drawable-nodpi/synaxis.png"
javac --release 11 -d "$tmp/test" android/src/ServerAddress.java android/src/AppLock.java android/test/*.java
java -cp "$tmp/test" io.github.memphisx.synaxis.ServerAddressTest
java -cp "$tmp/test" io.github.memphisx.synaxis.AppLockTest
javac --release 11 -cp "$jar" -d "$tmp/classes" android/src/*.java
"$tools/d8" --min-api 30 --lib "$jar" --output "$tmp" "$tmp"/classes/io/github/memphisx/synaxis/*.class
"$tools/aapt2" compile --dir "$tmp/res" -o "$tmp/res.zip"
"$tools/aapt2" link -I "$jar" --manifest android/AndroidManifest.xml --min-sdk-version 30 \
  --target-sdk-version 36 --version-code "$code" --version-name "${version#v}" \
  -o "$tmp/raw.apk" "$tmp/res.zip"
(cd "$tmp" && zip -q raw.apk classes.dex)
"$tools/zipalign" -f 4 "$tmp/raw.apk" "$tmp/aligned.apk"
apk="$tmp/aligned.apk"
if [[ $tag != --check-only ]]; then
  apk="$tmp/signed.apk"
  "$tools/apksigner" sign --ks "$tmp/key.p12" --ks-key-alias synaxis \
    --ks-pass env:ANDROID_KEYSTORE_PASSWORD --v4-signing-enabled false \
    --out "$apk" "$tmp/aligned.apk"
  unset ANDROID_KEYSTORE_PASSWORD
  "$tools/apksigner" verify --verbose --print-certs "$apk" | tee "$tmp/verification"
  digest=$(openssl dgst -sha256 -binary "$tmp/cert.der" | od -An -tx1 -v | tr -d '[:space:]')
  grep -Fqx "Signer #1 certificate SHA-256 digest: $digest" "$tmp/verification"
fi
"$tools/zipalign" -c 4 "$apk"
"$tools/aapt2" dump badging "$apk" > "$tmp/badging"
grep -F "package: name='io.github.memphisx.synaxis' versionCode='$code' versionName='${version#v}'" "$tmp/badging"
grep -F "launchable-activity: name='io.github.memphisx.synaxis.MainActivity'" "$tmp/badging"
"$tools/dexdump" "$apk" > "$tmp/dex"
grep -Fq "Class descriptor  : 'Lio/github/memphisx/synaxis/MainActivity;'" "$tmp/dex"
unzip -tq "$apk"
if [[ $tag == --check-only ]]; then exit 0; fi
mkdir -p "$out"
cp "$apk" "$out/synaxis-android.apk"
