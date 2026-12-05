#!/bin/sh
touch /tmp/mr-voice.disabled
[ -f /tmp/mr-voice.loop.pid ] && kill "$(cat /tmp/mr-voice.loop.pid 2>/dev/null)" 2>/dev/null
[ -f /tmp/mr-voice.pid ] && kill "$(cat /tmp/mr-voice.pid 2>/dev/null)" 2>/dev/null
rm -f /tmp/mr-voice.loop.pid /tmp/mr-voice.pid
rm -f /tmp/lifesgoodwithoutspying.claim.com.webos.service.voiceconductor
sleep 1
if [ -e /tmp/mr-voice.mounted ]; then
  grep -q " /usr/sbin/voiceconductor " /proc/mounts && umount /usr/sbin/voiceconductor
  rm -f /tmp/mr-voice.mounted
  systemctl start voiceconductor.service 2>/dev/null
fi
exit 0
