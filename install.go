package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
)

const logPath = "/tmp/luna-install.log"

type Step struct {
	Name   string
	Script string
	Chroot bool         // exécuté dans le nouveau système (artix-chroot /mnt)
	Pre    func() error // action Go exécutée avant le script
}

const svcFunc = `
svc() {
  case "$INIT" in
    openrc) rc-update add "$1" "${2:-default}" || true ;;
    runit)  if [ -d "/etc/runit/sv/$1" ]; then ln -sf "/etc/runit/sv/$1" /etc/runit/runsvdir/default/; fi ;;
    s6)     if [ -d /etc/s6/adminsv/default/contents.d ]; then touch "/etc/s6/adminsv/default/contents.d/$1"; s6-db-reload || true; fi ;;
    dinit)  if [ -e "/etc/dinit.d/$1" ]; then ln -sf "../$1" /etc/dinit.d/boot.d/; fi ;;
  esac
}
`

const scriptPartition = `
umount -R /mnt 2>/dev/null || true
cryptsetup close cryptroot 2>/dev/null || true
wipefs -af "$DISK"
BIOSBOOT=21686148-6449-6E6F-744E-656564454649
if [ "$UEFI" = 1 ]; then
  LAYOUT='size=1GiB, type=uefi, name=EFI\ntype=linux, name=luna\n'
elif [ "$ENCRYPT" = 1 ]; then
  LAYOUT="size=1MiB, type=$BIOSBOOT\nsize=1GiB, type=linux, name=boot\ntype=linux, name=luna\n"
else
  LAYOUT="size=1MiB, type=$BIOSBOOT\ntype=linux, name=luna\n"
fi
printf "label: gpt\n$LAYOUT" | sfdisk --wipe always --wipe-partitions always "$DISK"
partx -u "$DISK" 2>/dev/null || true
udevadm settle
`

const scriptFormat = `
umount -R /mnt 2>/dev/null || true
cryptsetup close cryptroot 2>/dev/null || true
TARGET="$ROOT"
if [ "$ENCRYPT" = 1 ]; then
  printf '%s' "$LUNA_LUKS" | cryptsetup -q luksFormat "$ROOT" --key-file -
  printf '%s' "$LUNA_LUKS" | cryptsetup open "$ROOT" cryptroot --key-file -
  TARGET=/dev/mapper/cryptroot
fi
mkfs.ext4 -F -L luna "$TARGET"
mount "$TARGET" /mnt
if [ -n "$BOOT" ]; then
  if [ "$BOOTFS" = ext4 ]; then
    mkfs.ext4 -F "$BOOT"
  elif [ "$MODE" = auto ] || [ "$(blkid -s TYPE -o value "$BOOT")" != vfat ]; then
    mkfs.fat -F32 "$BOOT"
  fi
  mkdir -p /mnt/boot
  mount "$BOOT" /mnt/boot
fi
`

const scriptBase = `
UCODE=""
if grep -q GenuineIntel /proc/cpuinfo; then UCODE=intel-ucode; fi
if grep -q AuthenticAMD /proc/cpuinfo; then UCODE=amd-ucode; fi
basestrap /mnt base base-devel $BASE_PKGS $UCODE
fstabgen -U /mnt > /mnt/etc/fstab
# Si fstabgen a écrit des chemins /dev/... (pas d'UUID visibles), les remplacer.
for dev in $(awk '$1 ~ "^/dev/" {print $1}' /mnt/etc/fstab); do
  uuid=$(blkid -s UUID -o value "$dev" || true)
  if [ -n "$uuid" ]; then sed -i "s|^$dev[[:space:]]|UUID=$uuid\t|" /mnt/etc/fstab; fi
done
`

const scriptConfig = `
ln -sf "/usr/share/zoneinfo/$TZ" /etc/localtime
hwclock --systohc || true
sed -i "s/^#\(en_US.UTF-8 UTF-8\)/\1/; s/^#\($LOCALE.UTF-8 UTF-8\)/\1/" /etc/locale.gen
locale-gen
echo "LANG=$LOCALE.UTF-8" > /etc/locale.conf
echo "KEYMAP=$KEYMAP" > /etc/vconsole.conf
if [ -f /etc/conf.d/keymaps ]; then sed -i "s/^keymap=.*/keymap=\"$KEYMAP\"/" /etc/conf.d/keymaps; fi
echo "$HOST" > /etc/hostname
if [ -d /etc/conf.d ]; then echo "hostname=\"$HOST\"" > /etc/conf.d/hostname; fi
printf '127.0.0.1 localhost\n::1 localhost\n127.0.1.1 %s.localdomain %s\n' "$HOST" "$HOST" > /etc/hosts
`

const scriptUser = `
id "$LUNA_USER" >/dev/null 2>&1 || useradd -m -G wheel -s /bin/bash "$LUNA_USER"
for g in audio video input storage optical; do
  if getent group "$g" >/dev/null; then usermod -aG "$g" "$LUNA_USER"; fi
done
printf '%s:%s\n' "$LUNA_USER" "$LUNA_PASS" | chpasswd
passwd -l root
if [ "$PRIV" = doas ]; then
  echo 'permit persist :wheel' > /etc/doas.conf
  chmod 0400 /etc/doas.conf
else
  echo '%wheel ALL=(ALL:ALL) ALL' > /etc/sudoers.d/10-wheel
  chmod 0440 /etc/sudoers.d/10-wheel
fi
# Au premier login : proposer la mise à jour du système.
touch "/home/$LUNA_USER/.luna-first-login"
chown "$LUNA_USER:" "/home/$LUNA_USER/.luna-first-login"
cat > /etc/profile.d/luna-first-login.sh <<EOF
if [ -f "\$HOME/.luna-first-login" ] && [ -t 0 ]; then
  rm -f "\$HOME/.luna-first-login"
  printf 'Welcome to Luna. Update the system now? [Y/n] '
  read -r luna_answer
  case "\$luna_answer" in n|N) ;; *) $PRIV pacman -Syu ;; esac
  unset luna_answer
fi
EOF
`

const scriptBrand = `
# Le système s'appelle Luna. ID reste "artix" pour les outils qui le testent.
sed -i 's/^NAME=.*/NAME="Luna Linux"/; s/^PRETTY_NAME=.*/PRETTY_NAME="Luna Linux"/' /usr/lib/os-release
# Garder ce fichier lors des mises à jour.
if ! grep -q '^NoUpgrade *= *usr/lib/os-release' /etc/pacman.conf; then
  sed -i 's|^\[options\]|[options]\nNoUpgrade = usr/lib/os-release|' /etc/pacman.conf
fi
chmod 755 /usr/share/luna/set-wallpaper
`

const scriptBoot = `
if [ "$ENCRYPT" = 1 ]; then
  sed -i 's/^HOOKS=.*/HOOKS=(base udev autodetect modconf kms keyboard keymap consolefont block encrypt filesystems fsck)/' /etc/mkinitcpio.conf
  mkinitcpio -P
  UUID=$(blkid -s UUID -o value "$ROOT")
  sed -i "s|^GRUB_CMDLINE_LINUX=.*|GRUB_CMDLINE_LINUX=\"cryptdevice=UUID=$UUID:cryptroot root=/dev/mapper/cryptroot\"|" /etc/default/grub
fi
sed -i 's/^GRUB_DISTRIBUTOR=.*/GRUB_DISTRIBUTOR="Luna"/' /etc/default/grub
if [ -f /boot/grub/themes/luna/theme.txt ]; then
  sed -i '/^#\?GRUB_THEME=/d; /^#\?GRUB_GFXMODE=/d' /etc/default/grub
  echo 'GRUB_THEME="/boot/grub/themes/luna/theme.txt"' >> /etc/default/grub
  echo 'GRUB_GFXMODE=auto' >> /etc/default/grub
fi
if [ "$UEFI" = 1 ]; then
  grub-install --target=x86_64-efi --efi-directory=/boot --bootloader-id=Luna
else
  grub-install --target=i386-pc "$DISK"
fi
grub-mkconfig -o /boot/grub/grub.cfg
`

const scriptServices = svcFunc + `
svc dbus
svc elogind boot
svc NetworkManager
if [ "$SWAP" = zram ]; then svc zramen; fi
if [ "$SWAP" = file ] && [ ! -f /swapfile ]; then
  fallocate -l 4G /swapfile
  chmod 600 /swapfile
  mkswap /swapfile
  echo '/swapfile none swap defaults 0 0' >> /etc/fstab
fi
`

const scriptDesktop = svcFunc + `
# Pilote graphique : détection automatique.
GPU=$(lspci | grep -Ei 'vga|3d|display' || true)
DRV="mesa"
case "$GPU" in *Intel*) DRV="$DRV vulkan-intel intel-media-driver" ;; esac
case "$GPU" in *AMD*|*ATI*|*Radeon*) DRV="$DRV vulkan-radeon" ;; esac
case "$GPU" in *NVIDIA*|*nVidia*)
  if [ "$KERNEL" = linux ]; then DRV="$DRV nvidia-open nvidia-utils"
  else DRV="$DRV nvidia-open-dkms nvidia-utils $KERNEL-headers"; fi ;;
esac
pacman -S --noconfirm --needed $DESKTOP_PKGS $DRV
svc "$DM"
# i3, bspwm, Hyprland : configuration de départ avec le fond d'écran Luna,
# pour les futurs utilisateurs (/etc/skel) et pour le compte déjà créé.
WP=/usr/share/backgrounds/luna/wallpaper.jpg
give_user() {
  install -D -m "$2" "/etc/skel/$1" "/home/$LUNA_USER/$1"
  chown -R "$LUNA_USER:" "/home/$LUNA_USER/.config"
}
if [ -f /etc/i3/config ] && [ ! -f /etc/skel/.config/i3/config ]; then
  install -D -m 644 /etc/i3/config /etc/skel/.config/i3/config
  echo "exec_always --no-startup-id feh --bg-fill $WP" >> /etc/skel/.config/i3/config
  echo "exec --no-startup-id nm-applet" >> /etc/skel/.config/i3/config
  give_user .config/i3/config 644
fi
EX=/usr/share/doc/bspwm/examples
if [ -f "$EX/bspwmrc" ] && [ ! -f /etc/skel/.config/bspwm/bspwmrc ]; then
  install -D -m 755 "$EX/bspwmrc" /etc/skel/.config/bspwm/bspwmrc
  install -D -m 644 "$EX/sxhkdrc" /etc/skel/.config/sxhkd/sxhkdrc
  echo "feh --bg-fill $WP &" >> /etc/skel/.config/bspwm/bspwmrc
  echo "pgrep -x nm-applet >/dev/null || nm-applet &" >> /etc/skel/.config/bspwm/bspwmrc
  if command -v alacritty >/dev/null; then sed -i 's/urxvt/alacritty/' /etc/skel/.config/sxhkd/sxhkdrc; fi
  give_user .config/bspwm/bspwmrc 755
  give_user .config/sxhkd/sxhkdrc 644
fi
if [ -f /usr/share/hypr/hyprland.conf ] && [ ! -f /etc/skel/.config/hypr/hyprland.conf ]; then
  install -D -m 644 /usr/share/hypr/hyprland.conf /etc/skel/.config/hypr/hyprland.conf
  echo "exec-once = swaybg -i $WP -m fill" >> /etc/skel/.config/hypr/hyprland.conf
  echo "exec-once = nm-applet --indicator" >> /etc/skel/.config/hypr/hyprland.conf
  give_user .config/hypr/hyprland.conf 644
fi
# Écran de connexion LightDM : image Luna.
if [ -f /etc/lightdm/lightdm-gtk-greeter.conf ]; then
  sed -i 's|^#\?background=.*|background=/usr/share/backgrounds/luna/login.jpg|' /etc/lightdm/lightdm-gtk-greeter.conf
fi
# GNOME, Cinnamon, MATE : compiler les réglages par défaut (fond d'écran).
if command -v dconf >/dev/null; then dconf update; fi
`

func initPkg(init string) string {
	if init == "s6" {
		return "s6-base"
	}
	return init
}

// layout calcule les partitions utilisées.
func layout(c *Config) (root, boot, bootfs string) {
	if c.DiskMode == "manual" {
		return c.RootPart, c.EFIPart, "vfat"
	}
	switch {
	case isUEFI():
		return partName(c.Disk, 2), partName(c.Disk, 1), "vfat"
	case c.Encrypt:
		return partName(c.Disk, 3), partName(c.Disk, 2), "ext4"
	}
	return partName(c.Disk, 2), "", ""
}

func desktopPkgs(c *Config) string {
	sel := selectedDesktops(c)
	if len(sel) == 0 {
		return ""
	}
	var p []string
	x11, xwm := false, false
	for _, d := range sel {
		p = append(p, d.Pkgs)
		x11 = x11 || d.X11
		xwm = xwm || (d.X11 && d.WM)
	}
	if x11 {
		p = append(p, "xorg-server xorg-xinit")
	}
	dm := displayManager(c)
	p = append(p, dm, dm+"-"+c.Init)
	if dm == "lightdm" {
		p = append(p, "lightdm-gtk-greeter")
	}
	if c.Recommended {
		p = append(p, "firefox pipewire pipewire-pulse wireplumber htop")
		if xwm {
			p = append(p, "alacritty")
		}
	}
	return strings.Join(p, " ")
}

func buildEnv(c *Config) []string {
	root, boot, bootfs := layout(c)
	b := func(v bool) string {
		if v {
			return "1"
		}
		return "0"
	}
	base := []string{initPkg(c.Init), "elogind-" + c.Init, c.Kernel, "linux-firmware", "grub", "efibootmgr", "os-prober",
		"networkmanager", "networkmanager-" + c.Init, "nano", "pciutils", "fastfetch"}
	if c.Priv == "doas" {
		base = append(base, "opendoas")
	}
	if c.Encrypt {
		base = append(base, "cryptsetup")
	}
	if c.Swap == "zram" {
		base = append(base, "zramen", "zramen-"+c.Init)
	}
	return append(os.Environ(),
		"DISK="+c.Disk, "ROOT="+root, "BOOT="+boot, "BOOTFS="+bootfs, "MODE="+c.DiskMode,
		"UEFI="+b(isUEFI()), "ENCRYPT="+b(c.Encrypt), "INIT="+c.Init, "KERNEL="+c.Kernel,
		"LOCALE="+c.Locale, "KEYMAP="+c.Keymap, "TZ="+c.Timezone, "HOST="+c.Hostname,
		"PRIV="+c.Priv, "SWAP="+c.Swap, "DM="+displayManager(c),
		"BASE_PKGS="+strings.Join(base, " "), "DESKTOP_PKGS="+desktopPkgs(c),
		"LUNA_USER="+c.User, "LUNA_PASS="+c.Pass, "LUNA_LUKS="+c.LuksPass)
}

func buildSteps(c *Config) []Step {
	var s []Step
	if c.DiskMode == "auto" {
		s = append(s, Step{Name: "Partitioning the disk", Script: scriptPartition})
	}
	s = append(s,
		Step{Name: "Formatting", Script: scriptFormat},
		Step{Name: "Installing the base system", Script: scriptBase},
		Step{Name: "Configuring language, clock and hostname", Script: scriptConfig, Chroot: true},
		Step{Name: "Creating the user account", Script: scriptUser, Chroot: true},
		Step{Name: "Applying the Luna look", Script: scriptBrand, Chroot: true, Pre: func() error { return installBranding("/mnt") }},
		Step{Name: "Installing the bootloader", Script: scriptBoot, Chroot: true},
		Step{Name: "Enabling services and swap", Script: scriptServices, Chroot: true},
	)
	if len(selectedDesktops(c)) > 0 {
		s = append(s, Step{Name: "Installing desktop / WM", Script: scriptDesktop, Chroot: true})
	}
	return s
}

// runStep exécute une étape et envoie chaque ligne de sortie à onLine.
func runStep(st Step, env []string, dry bool, log io.Writer, onLine func(string)) error {
	fmt.Fprintf(log, "\n=== %s ===\n", st.Name)
	if dry {
		fmt.Fprintln(log, st.Script)
		for _, l := range strings.Split(strings.TrimSpace(st.Script), "\n") {
			if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
				onLine("(dry run) " + l)
				time.Sleep(60 * time.Millisecond)
			}
		}
		return nil
	}
	if st.Pre != nil {
		if err := st.Pre(); err != nil {
			fmt.Fprintln(log, err)
			onLine(err.Error())
			return err
		}
	}
	var cmd *exec.Cmd
	if st.Chroot {
		if err := os.WriteFile("/mnt/root/.luna-step.sh", []byte(st.Script), 0700); err != nil {
			return err
		}
		defer os.Remove("/mnt/root/.luna-step.sh")
		cmd = exec.Command("artix-chroot", "/mnt", "/bin/bash", "-euo", "pipefail", "/root/.luna-step.sh")
	} else {
		cmd = exec.Command("/bin/bash", "-euo", "pipefail", "-c", st.Script)
	}
	cmd.Env = env
	pr, pw := io.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw
	done := make(chan struct{})
	go func() {
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 64*1024), 1024*1024)
		for sc.Scan() {
			fmt.Fprintln(log, sc.Text())
			if t := strings.TrimSpace(sc.Text()); t != "" {
				onLine(t)
			}
		}
		close(done)
	}()
	err := cmd.Run()
	pw.Close()
	<-done
	return err
}

// runUnattended installe sans interface à partir d'un fichier de configuration
// JSON (les champs de Config). Sert aux tests et aux installations automatiques.
func runUnattended(c *Config, dry bool) error {
	log, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	defer log.Close()
	env := buildEnv(c)
	for i, st := range buildSteps(c) {
		fmt.Printf("[%d] %s\n", i+1, st.Name)
		if err := runStep(st, env, dry, log, func(l string) { fmt.Println("    " + l) }); err != nil {
			return fmt.Errorf("%s: %w", st.Name, err)
		}
	}
	fmt.Println("Luna is installed.")
	return nil
}

// summary : écran récapitulatif. Renvoie true si l'utilisateur confirme.
func (u *UI) summary() bool {
	c := u.cfg
	root, boot, _ := layout(c)
	disk := c.Disk + " (automatic, whole disk)"
	if c.DiskMode == "manual" {
		disk = c.Disk + " (manual: root " + root
		if boot != "" {
			disk += ", EFI " + boot
		}
		disk += ")"
	}
	desk := "none (command line only)"
	if sel := selectedDesktops(c); len(sel) > 0 {
		n := make([]string, len(sel))
		for i, d := range sel {
			n[i] = d.Label
		}
		desk = strings.Join(n, ", ") + "  -  login manager: " + displayManager(c)
	}
	rows := [][2]string{
		{"Language", c.Locale + ".UTF-8"}, {"Keyboard", c.Keymap}, {"Timezone", c.Timezone},
		{"Disk", disk}, {"Filesystem", "ext4"}, {"Encryption", yesNo(c.Encrypt)}, {"Swap", c.Swap},
		{"Init system", c.Init}, {"Kernel", c.Kernel},
		{"Desktop / WM", desk}, {"Recommended", yesNo(c.Recommended)},
		{"Hostname", c.Hostname}, {"User", c.User + "  (admin with " + c.Priv + ", root locked)"},
	}
	warn := "Everything on " + c.Disk + " will be erased."
	if c.DiskMode == "manual" {
		warn = root + " will be formatted. Other partitions are kept."
	}
	sel := 1 // Back par défaut : pas d'effacement par accident
	for {
		u.frame([][2]string{{"←→", "move"}, {"Enter", "select"}, {"Esc", "back"}})
		w, h := u.size()
		u.box(2, 5, w-4, h-7, "Summary")
		for i, r := range rows {
			if 6+i < h-6 {
				u.put(5, 6+i, fmt.Sprintf("%-14s", r[0]), stDim)
				u.put(20, 6+i, clip(r[1], w-26), stBase)
			}
		}
		u.put(5, h-6, clip(warn, w-10), stErr)
		x := 5
		for i, b := range []string{"  Install now  ", "  Back  "} {
			st := stField
			if i == sel {
				st = stSel
			}
			x = u.put(x, h-4, b, st) + 2
		}
		u.s.Show()
		ev, ok := u.s.PollEvent().(*tcell.EventKey)
		if !ok {
			continue
		}
		switch ev.Key() {
		case tcell.KeyLeft, tcell.KeyUp:
			sel = 0
		case tcell.KeyRight, tcell.KeyDown, tcell.KeyTab:
			sel = 1 - sel
		case tcell.KeyEscape:
			return false
		case tcell.KeyEnter:
			return sel == 0
		}
	}
}

type progEvent struct {
	line string
	done bool
	err  error
}

func startInstall(u *UI) {
	u.busy("Install", "Checking connection...")
	isOnline = online()
	c := u.cfg
	if m := missing(c); m[0] != "Ready to install." {
		u.message("Install", "Not ready yet.\n\n"+strings.Join(m, "\n"), true)
		return
	}
	if c.DiskMode == "manual" && c.Encrypt && !isUEFI() {
		u.message("Install", "Encryption with manual partitioning needs a UEFI machine. Use automatic partitioning or turn encryption off.", true)
		return
	}
	if !u.summary() {
		return
	}
	log, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		u.message("Install", "Cannot write the log file: "+err.Error(), true)
		return
	}
	defer log.Close()
	steps, env := buildSteps(c), buildEnv(c)
	last := ""
	for i := 0; i < len(steps); {
		tries := 0
	retry:
		ch := make(chan progEvent, 64)
		go func(st Step) {
			err := runStep(st, env, u.dry, log, func(l string) {
				ch <- progEvent{line: l}
				u.s.PostEvent(tcell.NewEventInterrupt(nil))
			})
			ch <- progEvent{done: true, err: err}
			u.s.PostEvent(tcell.NewEventInterrupt(nil))
		}(steps[i])
		var stepErr error
		for running := true; running; {
			u.drawProgress(steps, i, last)
			u.s.PollEvent()
			for drained := false; !drained; {
				select {
				case e := <-ch:
					if e.done {
						running, stepErr = false, e.err
					} else {
						last = e.line
					}
				default:
					drained = true
				}
			}
		}
		if stepErr != nil {
			tries++
			if tries == 1 { // un nouvel essai automatique
				last = "Step failed, trying again..."
				goto retry
			}
			items := []Item{
				{Label: "Try again", Desc: "Run this step again. Check the internet connection first."},
				{Label: "Quit the installer", Desc: "Stop here. The log is in " + logPath},
			}
			k, ok := u.choose("Failed: "+steps[i].Name, items, 0, nil)
			if !ok || k == 1 {
				u.s.Fini()
				resetConsolePalette()
				fmt.Println("Luna install stopped at: " + steps[i].Name + "\nLast output: " + last + "\nLog: " + logPath)
				os.Exit(1)
			}
			tries = 0
			goto retry
		}
		i++
	}
	u.drawProgress(steps, len(steps), "Done.")
	u.finished()
}

func (u *UI) drawProgress(steps []Step, cur int, last string) {
	u.frame(nil)
	w, h := u.size()
	u.box(2, 5, w-4, h-7, "Installing Luna")
	for i, s := range steps {
		mark, st := "[  ]", stDim
		switch {
		case i < cur:
			mark, st = "[ok]", stBase
		case i == cur:
			mark, st = "[>>]", stAccent
		}
		if 7+i < h-8 {
			u.put(5, 7+i, mark+" "+s.Name, st)
		}
	}
	bw := w - 18
	fillW := bw * cur / len(steps)
	u.put(5, h-6, strings.Repeat("█", fillW), stAccent)
	u.put(5+fillW, h-6, strings.Repeat("░", bw-fillW), stBorder)
	u.put(7+bw, h-6, fmt.Sprintf("%3d%%", 100*cur/len(steps)), stBase)
	u.put(5, h-4, clip(last, w-10), stDim)
	u.s.Show()
}

// finished : écran de fin avec le logo.
func (u *UI) finished() {
	opts := []string{"Reboot", "Stay in the live system", "Open a shell in the new system"}
	sel := 0
	for {
		w, h := u.size()
		u.s.SetStyle(stBase)
		u.s.Clear()
		u.fill(0, 0, w, stTitle)
		t := "Luna installer - luna-install " + version
		u.put((w-runeLen(t))/2, 0, t, stTitle)
		y := u.drawLogo((h - 8) / 2)
		for _, l := range []string{"Luna is installed.", "Remove the installation media when you reboot."} {
			st := stBase
			if l == "Luna is installed." {
				st = stAccent
			}
			u.put((w-runeLen(l))/2, y, l, st)
			y++
		}
		y++
		for i, o := range opts {
			st, txt := stBase, "  "+o
			if i == sel {
				st, txt = stSel, "> "+o
			}
			u.put((w-34)/2, y+i, fmt.Sprintf("%-34s", txt), st)
		}
		u.fill(0, h-1, w, stKey)
		x := u.put(2, h-1, "↑↓", stKeyB)
		x = u.put(x+1, h-1, "move", stKey)
		x = u.put(x+3, h-1, "Enter", stKeyB)
		u.put(x+1, h-1, "select", stKey)
		u.s.Show()
		ev, ok := u.s.PollEvent().(*tcell.EventKey)
		if !ok {
			continue
		}
		switch ev.Key() {
		case tcell.KeyUp:
			sel = max(0, sel-1)
		case tcell.KeyDown:
			sel = min(len(opts)-1, sel+1)
		case tcell.KeyEnter:
			switch sel {
			case 0:
				u.s.Fini()
				resetConsolePalette()
				if !u.dry {
					run("umount", "-R", "/mnt")
					run("reboot")
				}
				os.Exit(0)
			case 1:
				u.s.Fini()
				resetConsolePalette()
				os.Exit(0)
			case 2:
				if !u.dry {
					u.s.Suspend()
					c := exec.Command("artix-chroot", "/mnt")
					c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
					c.Run()
					u.s.Resume()
				}
			}
		}
	}
}
