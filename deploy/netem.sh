#!/bin/sh
# Имитация радиоканала: если задан NETEM (например, "delay 40ms 15ms loss 5%"),
# правило tc netem вешается на все сетевые интерфейсы контейнера, кроме lo.
# Нужна возможность NET_ADMIN. Затем запускается переданная команда.
set -e
if [ -n "$NETEM" ]; then
  for dev in $(ls /sys/class/net | grep "^eth"); do
    tc qdisc replace dev "$dev" root netem $NETEM && echo "netem $dev: $NETEM"
  done
fi
exec "$@"
