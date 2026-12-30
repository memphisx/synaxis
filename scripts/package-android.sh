#!/usr/bin/env bash
# Build from the Android SDK without downloading a Gradle distribution or plugins.
set -euo pipefail
cd "$(dirname "$0")/.."
tag=${1:?usage: scripts/package-android.sh vMAJOR.MINOR.PATCH [output-directory]}
out=${2:-.cache/release}
sdk=${ANDROID_HOME:-${ANDROID_SDK_ROOT:-}}
tools="$sdk/build-tools/36.0.0"
jar="$sdk/platforms/android-36/android.jar"
if [[ ! -x "$tools/aapt2" || ! -f "$jar" ]]; then
  echo "Set ANDROID_HOME and install platforms;android-36 and build-tools;36.0.0" >&2
  exit 1
fi
if [[ ! $tag =~ ^v(0|[1-9][0-9]{0,3})\.(0|[1-9][0-9]{0,2})\.(0|[1-9][0-9]{0,2})$ ]]; then
  echo "Invalid Android release version" >&2
  exit 1
fi
code=$((BASH_REMATCH[1]*1000000+BASH_REMATCH[2]*1000+BASH_REMATCH[3]+1))
if ((code>2100000000)); then echo "Android version code overflow" >&2; exit 1; fi
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
tmp=$(cd "$tmp" && pwd -P)
mkdir -p "$out" "$tmp/res/drawable-nodpi" "$tmp/classes" "$tmp/test"
cp web/public/icon-512.png "$tmp/res/drawable-nodpi/synaxis.png"
javac --release 11 -d "$tmp/test" android/src/ServerAddress.java android/test/*.java
java -cp "$tmp/test" io.github.memphisx.synaxis.ServerAddressTest
javac --release 11 -cp "$jar" -d "$tmp/classes" android/src/*.java
"$tools/d8" --min-api 30 --lib "$jar" --output "$tmp" "$tmp"/classes/io/github/memphisx/synaxis/*.class
"$tools/aapt2" compile --dir "$tmp/res" -o "$tmp/res.zip"
"$tools/aapt2" link -I "$jar" --manifest android/AndroidManifest.xml --min-sdk-version 30 \
  --target-sdk-version 36 --version-code "$code" --version-name "${tag#v}" \
  -o "$tmp/raw.apk" "$tmp/res.zip"
(cd "$tmp" && zip -q raw.apk classes.dex)
"$tools/zipalign" -f 4 "$tmp/raw.apk" "$tmp/aligned.apk"
if [[ -n ${ANDROID_KEYSTORE_BASE64:-} || -n ${ANDROID_KEYSTORE_PASSWORD:-} ]]; then
  : "${ANDROID_KEYSTORE_PASSWORD:?Missing Android keystore password}"
  printf '%s' "${ANDROID_KEYSTORE_BASE64:?Missing Android keystore}" | openssl base64 -d -A > "$tmp/key.p12"
else
  echo "Preview signing key. Reinstall the app to change signing keys." >&2
  ANDROID_KEYSTORE_PASSWORD=$(openssl rand -hex 24)
  export ANDROID_KEYSTORE_PASSWORD
  keytool -genkeypair -keystore "$tmp/key.p12" -storetype PKCS12 -alias synaxis \
    -keyalg RSA -keysize 3072 -validity 10000 -storepass:env ANDROID_KEYSTORE_PASSWORD \
    -dname 'CN=Synaxis Preview' >/dev/null
fi
"$tools/apksigner" sign --ks "$tmp/key.p12" --ks-key-alias synaxis \
  --ks-pass env:ANDROID_KEYSTORE_PASSWORD --v4-signing-enabled false \
  --out "$tmp/signed.apk" "$tmp/aligned.apk"
"$tools/apksigner" verify --verbose --print-certs "$tmp/signed.apk"
"$tools/zipalign" -c 4 "$tmp/signed.apk"
"$tools/aapt2" dump badging "$tmp/signed.apk" > "$tmp/badging"
grep -F "package: name='io.github.memphisx.synaxis' versionCode='$code' versionName='${tag#v}'" "$tmp/badging"
grep -F "launchable-activity: name='io.github.memphisx.synaxis.MainActivity'" "$tmp/badging"
"$tools/dexdump" "$tmp/signed.apk" > "$tmp/dex"
grep -Fq "Class descriptor  : 'Lio/github/memphisx/synaxis/MainActivity;'" "$tmp/dex"
unzip -tq "$tmp/signed.apk"
cp "$tmp/signed.apk" "$out/synaxis-android.apk"
