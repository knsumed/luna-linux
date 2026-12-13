# Luna Linux

An Artix-based Linux distribution inspired by Princess Luna, installed from the console.

**The point of it is to have fun.**

Website: https://knsumed.github.io/luna-linux/

## What is here

| Path | What it is |
|---|---|
| `*.go` | `luna-install`, the text-mode installer |
| `branding/` | Logo (PNG and ASCII), boot menu theme, wallpaper, login image, fastfetch config |
| `iso/` | `build.sh` builds the Luna ISO from the official Artix base ISO |
| `docs/` | The website, served with GitHub Pages |
| `tools/` | Scripts that take the installer screenshots |
| `screenshots/` | Installer and site screenshots |

## Try the installer

```sh
go build -o luna-install .
./luna-install --demo        # fake disks and networks, writes nothing
./luna-install --dry-run     # real disks detected, writes nothing
```

On the Luna live ISO the installer starts by itself. A real install writes its log to `/tmp/luna-install.log`.

`./luna-install --unattended settings.json` installs without the interface, from a JSON file with the installer settings (`Disk`, `User` and `Pass` are required).

## Build the ISO

As root, with `xorriso`, `squashfs-tools`, `go` and `curl` installed:

```sh
iso/build.sh
```

The ISO is written to `iso/out/`.

## Credits

Luna is a fan-made project and is not affiliated with or endorsed by Hasbro. My Little Pony and Princess Luna are trademarks of Hasbro, Inc. The wallpaper, boot and login images are fan art by their respective artists. Luna is based on Artix Linux and is not an official Artix project.
