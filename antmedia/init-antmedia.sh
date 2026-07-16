#!/bin/sh
set -eu

runtime=/usr/local/antmedia
start_script="$runtime/start.sh"
live_properties="$runtime/webapps/live/WEB-INF/red5-web.properties"

# Ant Media's stock start script normally clears server.name. Preserve the
# Compose environment value so Docker's private address is never advertised.
sed -i \
  's/^REPLACE_CANDIDATE_ADDRESS_WITH_SERVER_NAME=false$/REPLACE_CANDIDATE_ADDRESS_WITH_SERVER_NAME=true/' \
  "$start_script"
sed -i \
  's/^SERVER_ADDRESS=$/SERVER_ADDRESS=${ANT_MEDIA_SERVER_NAME}/' \
  "$start_script"

# The upstream script expects the licence as a command-line flag. Keeping the
# existing environment value avoids putting the key in the container command.
sed -i \
  's/^LICENSE_KEY=$/LICENSE_KEY=${LICENSE_KEY}/' \
  "$start_script"

set_property() {
  key=$1
  value=$2
  file=$3

  if grep -q "^${key}=" "$file"; then
    sed -i "s|^${key}=.*|${key}=${value}|" "$file"
  else
    printf '\n%s=%s\n' "$key" "$value" >> "$file"
  fi
}

# Ant Media 3.x binds AppSettings from the settings.* namespace. Keep the
# legacy keys as well so the same runtime volume remains compatible with 2.x.
set_property settings.webRTCPortRangeMin "${ANT_MEDIA_WEBRTC_PORT_MIN:-62200}" "$live_properties"
set_property settings.webRTCPortRangeMax "${ANT_MEDIA_WEBRTC_PORT_MAX:-62300}" "$live_properties"
set_property webRTCPortRangeMin "${ANT_MEDIA_WEBRTC_PORT_MIN:-62200}" "$live_properties"
set_property webRTCPortRangeMax "${ANT_MEDIA_WEBRTC_PORT_MAX:-62300}" "$live_properties"
set_property webRTCFrameRate 30 "$live_properties"
set_property webRTCKeyframeTime 1000 "$live_properties"
set_property rtmpPlaybackEnabled false "$live_properties"
set_property settings.replaceCandidateAddrWithServerAddr true "$live_properties"
set_property replaceCandidateAddrWithServerAddr true "$live_properties"
# Allow only localhost and containers on Docker's private bridge ranges to call
# the application REST API. Public clients use Source Registry's read-only API.
set_property ipFilterEnabled true "$live_properties"
set_property remoteAllowedCIDR "${ANT_MEDIA_REST_ALLOWED_CIDR:-127.0.0.1,172.16.0.0/12,192.168.32.0/20}" "$live_properties"
