# Card helper for PC and laptop

[Back to the overview](../../README.en.md) · [Deutsch](../de/kartenhelfer.md)

The card helper is a small program for a second computer that lends its graphics card to the server. It has no interface, and no model files are stored there. While loading, the server sends its share of the model over the network into the card's memory.

## Is it worth it?

Yes, if the card in your PC is much newer than those in the server. With four RX 570 and an unmodified engine, Qwen4 wrote 20.7 tokens per second on our setup. With an RX 7800 XT and an RTX 5070 Ti from the home network it was up to 45.

You need:

- Linux on the other computer. Windows does not work.
- a card with at least 4 GB that supports Vulkan
- a **network cable**. In our home, the delay over Wi-Fi was a hundred times higher than over cable, which makes it useless for this.
- the **same commit** of llama.cpp on both computers, built with `-DGGML_RPC=ON`

> **Unmodified llama.cpp is the best tested choice.** With the patched engine for old cards, the switch `LLAMA_SCHED2` must stay out as soon as network cards help. See [A faster engine](models.md#a-faster-engine-for-old-cards).

## 1. Put the folder together

Build GPUSquad and llama.cpp as described in [Installation](installation.md). Then collect everything in the GPUSquad folder:

```bash
mkdir helper
cp bin/kartenhelfer cmd/kartenhelfer/*.sh helper/
cp -a PATH_TO/llama.cpp/build/bin/ggml-rpc-server PATH_TO/llama.cpp/build/bin/libggml* helper/
```

Copy the folder `helper` to the other computer.

## 2. Set it up

Tested with CachyOS on one PC and one laptop. On the **other computer**, with your normal account and without sudo in front:

```bash
cd helper
bash einrichten.sh ADDRESS_OF_THE_SERVER
```

The script checks the card, sets up a service and, if a ufw firewall is running, lets only the server reach port 50052. It asks for your password for some steps. If `vulkaninfo` is missing, it tries to install it with `pacman`. On Debian or Fedora, install `vulkan-tools` beforehand. The script is untested there.

**Without a ufw firewall, only the code protects you.** In that case block port 50052 yourself for everyone but the server.

If the helper should not start at boot:

```bash
bash einrichten.sh ADDRESS_OF_THE_SERVER von-hand
```

`von-hand` means "by hand". You then switch it on and off with **Karte leihen** (lend card) in the application menu. It runs once right after setup.

## 3. Connect

Show the code:

```bash
~/.local/share/kartenhelfer/programm/kartenhelfer code
```

In the interface, go to **Models, External, Computer at home** as an admin and enter name, address and code. The card then appears in the overview next to those of the server.

The code consists of a key and a checksum. The checksum lets the server spot an impostor before it reveals the key.

## Day to day

- On a card with a screen attached, GPUSquad tries to keep an extra 1 GB free. That is not enough for games or other graphics software. Unload the model first.
- If you switch off the PC, the model is unloaded and the interface tells you. On our setup that took 12 seconds.
- Once cards are connected, you can choose for each model whether **all** cards help or **only this computer**.
- Updating GPUSquad does not unload models from network cards, as long as that part has not changed.

## Setting the fans from the server

This works only for AMD cards in a PC, not for Nvidia and not in laptops. Once on the other computer, in the folder `helper`:

```bash
sudo bash luefter-einrichten.sh YOUR_USER_NAME
```

For newer AMD cards (from RX 7000) the script changes a Linux kernel setting and asks you to reboot. That part is written for Arch and CachyOS. Add `weg` (away) to the end of the command to undo it.

## A tighter sandbox (untested)

Normally the helper runs under your own account. The developers of the compute program behind it call it fragile and insecure themselves. A prepared script runs it under an account of its own that cannot see your files and reaches only the server:

```bash
sudo bash eigenes-konto.sh YOUR_USER_NAME ADDRESS_OF_THE_SERVER
```

**We have not tried this script yet.** Use `weg` instead of the address to undo it.

## Disconnecting and removing

**Disconnect** in the interface also makes the code invalid. The other computer has to be on for that. If it was off, renew the code there yourself and restart the helper:

```bash
~/.local/share/kartenhelfer/programm/kartenhelfer code neu
systemctl --user restart kartenhelfer
```

To remove it completely: `bash einrichten.sh weg`

For developers: [description of the card helper](../../cmd/kartenhelfer/README.md) (German)
