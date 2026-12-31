# Installation step by step

[Back to the overview](../../README.en.md) · [Deutsch](../de/installation.md)

You build two things: **GPUSquad** itself and the **engine**. The engine is llama.cpp, the program that runs the language models. After that, one command sets everything up as services.

The command, the services and the folders are still called `kiserver` for now. Messages in the terminal are in German. Where you need to recognise or answer one, this page translates it.

## What has been tested?

| System | Status |
|---|---|
| CachyOS (Arch) | runs like this on our server |
| Debian 13 | the program starts, everything else in this guide is **untested** there |
| Fedora 45 | the program starts, everything else in this guide is **untested** there |

We put the package lists below together ourselves and have not run them from start to finish on a freshly installed system. If something is missing, please tell us.

systemd is required. The installation stops without it.

## 1. Install packages

**CachyOS and Arch:**

```bash
sudo pacman -S --needed base-devel git go nodejs npm cmake ninja shaderc \
  vulkan-headers spirv-headers vulkan-icd-loader vulkan-tools vulkan-radeon \
  bubblewrap polkit python
```

**Debian 13 (untested):**

```bash
sudo apt install build-essential git cmake ninja-build libvulkan-dev glslc spirv-headers \
  mesa-vulkan-drivers vulkan-tools bubblewrap polkitd python3 python3-venv curl openssl
```

**Fedora 45 (untested):**

```bash
sudo dnf install gcc-c++ git cmake ninja-build vulkan-loader-devel vulkan-headers glslc \
  spirv-headers-devel mesa-vulkan-drivers vulkan-tools bubblewrap polkit python3 curl openssl
```

GPUSquad requires **Go 1.27** and is built with **Node 26**. Check with `go version` and `node --version`. If your distribution ships older versions, get them from [go.dev](https://go.dev/dl/) and [nodejs.org](https://nodejs.org). An Nvidia card also needs Nvidia's own driver.

What the most important packages are for:

- `vulkan-tools` contains `vulkaninfo`, which tells the engine the right order of the cards.
- `bubblewrap` builds the sandbox for projects and agents. Without it there are no projects.
- `polkit` lets the interface do exactly two things: restart or switch off the machine, and create Linux accounts for new people.

## 2. Check your cards

```bash
vulkaninfo --summary
```

Every card has to show up as a `deviceName`. If one is missing, GPUSquad cannot help either. Read [Hardware](hardware.md) first.

## 3. Build GPUSquad

Use your normal account, not root:

```bash
git clone https://github.com/Anarki-LNX/GPUSquad.git gpusquad
cd gpusquad
go run ./tools/check
```

The last command fetches the building blocks of the interface, runs all tests and builds the programs into `bin/`. It ends with "Alles in Ordnung" (all good).

To look around with made-up cards:

```bash
./bin/kiserver -simulate five
```

To try your real cards without installing anything:

```bash
./bin/kiserver -engine PATH_TO/llama-server
```

Open <http://localhost:8090> for either. Without an installation, all parts run under your own account. That is meant for testing, not for several people.

## 4. Build the engine

On our server, llama.cpp at commit `0376b39` worked in every mode, including cards from the home network. Newer versions may work but are untested. Very old ones do not, because GPUSquad manages several models through a single `llama-server`.

```bash
git clone https://github.com/ggml-org/llama.cpp
cd llama.cpp
git checkout 0376b39
cmake -B build -G Ninja -DCMAKE_BUILD_TYPE=Release -DGGML_VULKAN=ON -DGGML_RPC=ON
cmake --build build
```

`GGML_VULKAN` turns on computing on the cards. You only need `GGML_RPC` if a [PC or laptop should help](card-helper.md). It does no harm otherwise.

With old AMD cards, a [faster engine](models.md#a-faster-engine-for-old-cards) may be worth a look later. Start with this one anyway, so you know the rest is fine.

## 5. Set it up

In the GPUSquad folder:

```bash
sudo ./bin/kiserver install
sudo kiserver engine-add PATH_TO/llama.cpp/build/bin
```

`install` creates accounts, folders and services and checks that the server answers. `engine-add` copies the engine and tries it. If it does not start, the old one stays in use.

| Place | What is in it |
|---|---|
| `/usr/local/bin/kiserver` | the program |
| `/var/lib/kiserver` | users, chats, settings, pictures, certificate |
| `/srv/kiserver/modelle` | model files |
| `/srv/kiserver/motoren` | versions of llama.cpp |
| `/srv/kiserver/projekte` | projects, one folder per person |
| `/srv/kiserver/sicherungen` | backups |

Models are big. You can mount a second disk at `/srv/kiserver/modelle` before installing.

## 6. Firewall

If the server runs a firewall, open two ports **for your home network only**. With ufw, for a single device:

```bash
sudo ufw allow proto tcp from ADDRESS_OF_YOUR_DEVICE to any port 8443
sudo ufw allow proto tcp from ADDRESS_OF_YOUR_DEVICE to any port 8090
```

Port 8443 is the interface. Port 8090 only shows the page that hands out the certificate. Do **not** forward either port from the internet in your router.

## 7. Certificate and first account

1. Open `http://192.168.1.50:8090` in the browser, using your server's address. This page is in German.
2. Download the certificate ("Zertifikat herunterladen") and compare the fingerprint. On the server, this command shows it:

   ```bash
   sudo journalctl -u kiserver | grep -i fingerabdruck
   ```

3. Add the certificate to your device as a trusted certificate authority. On Android, search the settings for "CA certificate". On an iPhone, install the profile and then turn on trust under General, About, Certificate Trust Settings. On Linux, import it in the browser's certificate settings.
4. Continue to `https://192.168.1.50:8443`.
5. Get the setup code and create the first account. It receives all rights.

   ```bash
   sudo journalctl -u kiserver | grep -i code
   ```

The code changes every time the server starts, so take the last one. The password needs at least 12 characters.

## 8. Your first model

Under **Models** you search for a model, download it and press **Load**. Searching and downloading talks to huggingface.co. Start small, for example with a model of 3 to 8 billion parameters in the `Q4_K_M` version. [Models](models.md) explains what the names mean.

## Web search for the chat (optional)

```bash
sudo bash installation/suche-einrichten.sh
```

The script downloads a fixed version of SearXNG and sets it up as its own service that only answers on the server itself. It needs Python with `venv`, plus `git`, `curl` and `openssl`. Without it, models can calculate but not look anything up.

To remove it again: `sudo bash installation/suche-einrichten.sh weg`

Generating pictures has [its own guide](pictures.md).

## Updating

```bash
cd gpusquad
git pull
go run ./tools/check
sudo ./bin/kiserver install
```

This is what happens:

1. The database and the old services are saved.
2. The program tells you whether the update unloads a model, and then asks. Only typing `ja` (yes) continues.
3. The new version starts and is checked.
4. If a step fails, the previous program, services and database come back.

You install a new engine the same way as the first one, with `engine-add`. That unloads any loaded models.

## Back to the previous version

```bash
sudo kiserver rollback
```

You lose everything added to chats and settings since the update. Only the one version before is kept. Confirm with `ja`.

## Backups

A backup is made every night at half past three and read back as a test. If the machine was off, it is made after the next start. The last 14 are kept. If the models are on another disk, a second copy goes there into the folder `.sicherungen`.

```bash
sudo kiserver backup             # back up now
sudo kiserver restore FILE       # restore
```

A backup contains users, chats, pictures, the certificate and projects. It does **not** contain model files. Stored API keys and the codes of connected computers can only be read on the same machine.

**Copy the backups to another device.** Otherwise they are no use when the server breaks.

> **To be honest:** `rollback` and `restore` have automatic checks built in, but in their current form we have never run either of them on our server. Try them before you rely on them.

## Removing it

```bash
sudo kiserver uninstall          # removes program and services, data stays
sudo kiserver uninstall -alles   # also projects, models, chats and backups
```

Both ask first, and only typing `ja` continues. The second one cannot be undone. Linux accounts of people stay in both cases. Remove the web search with its own script beforehand.

## All commands

`kiserver help` lists every command. These are the ones you are most likely to need:

| Command | What for |
|---|---|
| `sudo kiserver engine-add FOLDER` | use a new engine |
| `sudo kiserver image-add FOLDER` | set up program and models for pictures |
| `sudo kiserver reset-password NAME` | new password when someone is locked out |
| `sudo kiserver person NAME` | create a Linux account for terminals and projects |
| `sudo kiserver person-system NAME ACCOUNT` | let an admin open terminals with their real account |
| `kiserver terminal NAME` | open or resume a terminal, also over SSH |
| `sudo kiserver check-log` | check whether the log was tampered with |
