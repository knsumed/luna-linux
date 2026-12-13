# Luna live : lancer l'installeur sur le premier terminal.
if [ "$(tty)" = /dev/tty1 ] && [ -z "$LUNA_STARTED" ]; then
  export LUNA_STARTED=1
  luna-install
  echo
  echo "Type luna-install to start the installer again."
fi
