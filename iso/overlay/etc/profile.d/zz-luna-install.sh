# Luna live : lancer l'installeur une fois, sur le premier terminal, pour root.
if [ "$(id -u)" = 0 ] && [ "$(tty)" = /dev/tty1 ] && [ ! -e /run/luna-install-started ]; then
  touch /run/luna-install-started
  luna-install
  echo
  echo "Type luna-install to start the installer again."
fi
