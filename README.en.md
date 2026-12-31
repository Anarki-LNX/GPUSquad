<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/bilder/kopf-dunkel.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/bilder/kopf-hell.svg">
    <img alt="GPUSquad" src="docs/bilder/kopf-hell.svg" width="820">
  </picture>
</p>

# GPUSquad

[Deutsch](README.md) · **English**

**Turn a Linux machine full of graphics cards into your own AI server.** Old mining cards are welcome, and the card in your PC or laptop can lend a hand.

GPUSquad is a web interface with a small server behind it. You see your cards, drag a language model onto them and start typing. It grew up on a retired mining rig with Radeon RX 570 cards, 8 GB of memory each.

> **Status: 0.1.0, still being tried out.** So far it runs on exactly one server. Expect bugs, keep backups and do not expose it to the internet. The command, the services and the folders are still called `kiserver`, the project's old name.

| Orbit Dark, the cards as chips | Talking | On the phone |
|---|---|---|
| ![Overview in the theme Orbit Dark](docs/bilder/uebersicht.webp) | ![Page for talking](docs/bilder/sprechen.webp) | ![Overview on a phone](docs/bilder/handy.webp) |

The pictures show sample data. Five more themes come with it, light and dark.

## Who is it for?

- You have old graphics cards lying around and wonder what they can still do with AI.
- You want your conversations to stay at home.
- Several people in your household should share one server, each with their own account.
- You enjoy tinkering and are comfortable in a Linux terminal.

It is not a great fit if you want something that works without any tinkering, only use Windows or macOS, or need to serve many people at once.

## What it does

| Area | What you get |
|---|---|
| **Overview** | Every card with temperature, power, fans, memory and tokens per second. A token is a piece of a word, usually a little shorter than a word |
| **Models** | Search and download from Hugging Face, spread models across cards, measure speed. You see whether a model fits before you load it |
| **Cards from your home network** | A PC or laptop lends its card. The model files stay on the server |
| **Chat** | Separate conversations for each person. The model can search the web, read pages and calculate exactly, if you allow it |
| **Team** | Two to six models answer the same question, one sums up |
| **Pictures** | Image generation with Z-Image Turbo and a queue. Everyone sees only their own pictures |
| **Speaking** | Click, say a sentence, hear the answer. A module you can add, still being tried out |
| **Projects** | A project manager, a worker and a reviewer, all three language models, work on your project inside a sandbox |
| **Terminals** | Linux terminals in the browser that keep running when you close it |
| **Fans** | A minimum speed for each card, where card and driver allow it |
| **Other programs** | An API in the usual OpenAI format, with a separate key for each program |
| **External models** | OpenAI, Anthropic and providers with an OpenAI-compatible API, if you add them yourself |

The interface is available in German and English. Terminal commands and the agents' built-in rules are German only for now.

## What hardware?

You need a Linux machine with systemd and cards that work with Vulkan, an interface that lets programs compute on graphics cards.

| Card | Status |
|---|---|
| AMD RX 570 with 8 GB, four of them in the server | works, this is where the project was born |
| AMD RX 7800 XT, over the home network | works |
| Nvidia RTX 5070 Ti laptop card with 12 GB, over the home network | works |
| Other AMD cards with Vulkan | should work, untested |
| Nvidia cards in the server itself | planned for, untested |
| Intel cards | untested, the interface does not show them |
| No graphics card | small models on the processor, slowly |

Our server has an older four-core processor and 16 GB of system memory, and each card hangs on a single PCIe lane. System memory gets tight quickly with models that bring a large lookup table. More in [Hardware](docs/en/hardware.md).

## Quick start without a graphics card

This lets you look around without setting anything up. All cards and readings are made up. You need Go 1.27 and Node 26.

```bash
git clone https://github.com/Anarki-LNX/GPUSquad.git gpusquad
cd gpusquad
go run ./tools/check
./bin/kiserver -simulate five
```

The third command fetches the building blocks of the interface, runs all tests and builds the programs. Then open <http://localhost:8090>.

## Installation with one line

Works as soon as the first release is out. **So far tested only against simulated systems, not on a fresh machine.**

```bash
curl -fsSL https://github.com/Anarki-LNX/GPUSquad/releases/latest/download/install.sh | bash
```

For Arch/CachyOS, Debian, Ubuntu, Fedora and openSUSE with an AMD or Nvidia card and a working Vulkan driver. The script first shows what it will do and asks once. The same command updates. Reading it first, options and the way back: [Installer](docs/INSTALLER.md#english).

## Installation by hand

The full version with package names and firewall is in [Installation step by step](docs/en/installation.md).

1. Build GPUSquad as in the quick start.
2. Build the engine. That is [llama.cpp](https://github.com/ggml-org/llama.cpp), the program that runs the models. It is not included here.
3. Set up both:

```bash
sudo ./bin/kiserver install
sudo kiserver engine-add FOLDER_WITH_LLAMA_SERVER
```

4. Open `http://192.168.1.50:8090` in the browser, using your server's address. The page explains how your device learns to trust the certificate. After that you continue over an encrypted connection on port 8443.
5. Create the first account with the setup code:

```bash
sudo journalctl -u kiserver | grep -i code
```

| System | Status |
|---|---|
| CachyOS (Arch) | runs on our server |
| Debian 13 | the program starts, installation untested |
| Fedora 45 | the program starts, installation untested |
| Others | untested |

## Updating and going back

```bash
sudo ./bin/kiserver install      # from the freshly built folder
sudo kiserver rollback           # back to the previous version
```

An update first saves the database and the old services. Loaded models keep running as long as the computing part has not changed. If one would have to be unloaded, the program asks first. If the new version does not answer, the old one comes back by itself.

`rollback` loses chats and settings made since the update. **Updates have run on our server many times. Going back and restoring a backup have never been needed there in their current form and are not proven in an emergency.** So copy your backups to another device as well.

## Using the cards of a PC or laptop

The other computer only runs the small **card helper**. It shows its card to the server and lets the server compute on it. The connection is encrypted and needs a code. Use a network cable, Wi-Fi is too slow.

Enter address and code in the interface under **Models, External, Computer at home**. The steps are in [Card helper](docs/en/card-helper.md).

## Security in brief

- Made for your home network, **not for the open internet**. No security company has audited it.
- The connection to the browser is encrypted with a certificate issued by your own server.
- Server, engine, image program, network cards and fans are separate services with few rights. The engine and the image program have no network access.
- Agents work in a sandbox. A command only gets network access after you say yes. **It can then also reach devices in your home network.**
- The chat never switches to an external model by itself.

More in [Users and security](docs/en/users-and-security.md). Found a hole? Please do not report it in public, follow [SECURITY.en.md](SECURITY.en.md) instead.

## Measurements

Everything was measured on 29 and 30 December 2026 on **one single server**, mostly with only one to four runs. It shows a direction and is not a proper benchmark. The server has four RX 570 cards with 8 GB, each on one PCIe lane. "Network" means over a 1 Gbit/s cable. Unless noted otherwise, the numbers are writing speed in the chat.

**With unmodified llama.cpp (commit 0376b39):**

| Model and quantisation | Cards | Conversation (tokens) | Writing (tokens/s) |
|---|---|---|---|
| Llama 3.2 3B, Q4_K_M | one RX 570, llama.cpp directly, five runs | | 60 |
| Qwen4 35B-A3B, UD-Q4_K_M | four RX 570 | not recorded | 20.7 |
| Qwen4 35B-A3B, UD-Q4_K_M | RX 7800 XT (network), two RX 570 | 32,768 | 26.9 and 27.0 |
| Qwen4 35B-A3B, UD-Q4_K_M | RX 7800 XT and RTX 5070 Ti (network), last step on one RX 570 | 65,536 | 44.7 |
| NemoChonk 95B-A7B, UD-Q2_K_XL | RX 7800 XT and RTX 5070 Ti (network), three RX 570 | 65,536 | 24.6 |
| Inkling 2 Mini, UD-Q4_K_XL | RX 7800 XT and RTX 5070 Ti (network), last step on one RX 570 | 16,384 | 27.5 and 27.9 |

**With a modified engine, only the four RX 570:** Qwen4 35B-A3B, UD-Q4_K_M, conversation of 16,384 tokens, llama.cpp b13494 with the Rosetta-Valight patch. Three short tasks without randomness (temperature 0), middle value.

| Setting | Writing (tokens/s) |
|---|---|
| Patched program, all switches off | 26.1 |
| plus guessing ahead (1 token) and choosing the token on the card | 35.3 |
| plus the Valight speed-ups | 41.7 and 42.7 |

In the GPUSquad chat, with guessing ahead and a small engine change of our own, it was mostly 38 to 47 tokens per second.

**The speed-up is not our work.** It comes from [Rosetta-Valight](https://github.com/yuyoi/Rosetta-Valight) by yuyoi (MIT licence). Our finished engine folder and our small change to it are not in this repository. [Models](docs/en/models.md#a-faster-engine-for-old-cards) explains how to build one yourself.

**Pictures:** Z-Image Turbo (Q6_K) on two RX 570, eight steps, one picture each: 1024 × 1024 in 226 seconds, 1280 × 720 in 194 seconds, 79 °C at most.

Speed says nothing about the quality of the answers. Measurements of the interface itself are in [docs/MESSWERTE.md](docs/MESSWERTE.md) (German).

## Limits and known bugs

- **The patched engine with network cards:** the switch `LLAMA_SCHED2` crashed Qwen4 as soon as cards from the home network helped without guessing ahead. Leave it out in that case. Without it, one long run with an RX 7800 XT on the network was clean. Nothing beyond that has been tried.
- **Guessing ahead does not work over the network.** One attempt managed only 2.1 tokens per second. GPUSquad blocks it while network cards may help.
- **Agents and your home network:** a command that was allowed to use the network is not limited to the internet.
- **At most eight cards** of other computers at a time.
- **No files in the chat.** You cannot attach photos, PDFs or Word documents.
- **Barely tried:** long-term operation, several people at once, external providers, signing in with a ChatGPT plan, the separate account for the card helper.
- **No packages for package managers.** There is the install script, or you build by hand.

If something goes wrong: [Troubleshooting](docs/en/troubleshooting.md) and [FAQ](docs/en/faq.md).

## Roadmap

No dates and no promises:

- move the command, services and folders to the new name
- keep agents away from the home network
- skills: models write their own instructions, test them and reuse them
- attach files in the chat
- plugins, themes without rebuilding, packages for Arch, Debian and Fedora

More ideas are collected in [docs/IDEEN.md](docs/IDEEN.md) (German).

## Guides

- [Installation](docs/en/installation.md)
- [Hardware for old mining cards](docs/en/hardware.md)
- [Models and how they are spread](docs/en/models.md)
- [Card helper for PC and laptop](docs/en/card-helper.md)
- [Users and security](docs/en/users-and-security.md)
- [Projects and agents](docs/en/projects.md)
- [Pictures](docs/en/pictures.md)
- [Speaking](docs/en/voice.md)
- [Troubleshooting](docs/en/troubleshooting.md)
- [FAQ](docs/en/faq.md)

**For developers (in German, names in the code are English):** [Architecture](ARCHITEKTUR.md), [Where do I change what?](docs/WO-AENDERE-ICH-WAS.md), [API](docs/SCHNITTSTELLE.md), [Decisions](docs/ENTSCHEIDUNGEN/README.md), [Dependencies](docs/ABHAENGIGKEITEN.md), [Building a theme](docs/THEME-BAUEN.md), [Building a plugin](docs/PLUGIN-BAUEN.md), [Changelog](CHANGELOG.md)

## Contributing

Reports from other hardware help the most: what works, what does not, with which card and system? See [CONTRIBUTING.en.md](CONTRIBUTING.en.md).

## Licence

**Open to everyone, also for making money.** You may use, change, share and sell GPUSquad. In return:

- **Name the origin.** If you pass it on or offer a modified version over a network, "Based on GPUSquad by Anarki-LNX" with the link has to stay visible.
- **Stay open.** Your changes then have to be available as source code under the same licence.

The exact terms are in the licence [AGPL-3.0](LICENSE) and in [NOTICE.md](NOTICE.md). Models come with their own licences, shown next to the model in the interface where known.

## Thanks

GPUSquad stands on the work of others:

- [llama.cpp](https://github.com/ggml-org/llama.cpp) runs the language models and can bring in cards of other computers
- [stable-diffusion.cpp](https://github.com/leejet/stable-diffusion.cpp) paints the pictures
- [sherpa-onnx](https://github.com/k2-fsa/sherpa-onnx) and Parakeet by NVIDIA listen, ZONOS3-Mini by Zyphra speaks
- [Rosetta-Valight](https://github.com/yuyoi/Rosetta-Valight) by yuyoi makes old Radeon cards much faster
- [SearXNG](https://github.com/searxng/searxng) searches the web
- [bubblewrap](https://github.com/containers/bubblewrap) keeps the agents in their sandbox
- [Mesa](https://www.mesa3d.org) with its Vulkan driver for AMD cards
- Go, [SQLite in Go](https://gitlab.com/cznic/sqlite), [React](https://react.dev), [xterm.js](https://xtermjs.org), [Dockview](https://dockview.dev), [uPlot](https://github.com/leeoniya/uPlot), [cmdk](https://github.com/pacocoursey/cmdk), and the typefaces Mona Sans and JetBrains Mono

All bundled packages with version and licence are listed under [Dependencies](docs/ABHAENGIGKEITEN.md).
