# Troubleshooting

[Back to the overview](../../README.en.md) · [Deutsch](../de/fehlerhilfe.md)

## Look here first

```bash
systemctl status kiserver kiserver-motor
sudo journalctl -u kiserver -n 50
sudo journalctl -u kiserver-motor -n 50
sudo journalctl -k | grep -i amdgpu
```

The first command shows whether the services are running. The next two show the latest messages of the server and the engine. The last one shows what the Linux kernel says about AMD cards.

**Before you publish any output:** remove host names, user names, addresses and keys.

## Installation

Messages in the terminal are in German.

| Problem | What helps |
|---|---|
| "systemd läuft hier nicht" (no systemd here) | GPUSquad can only be installed with systemd |
| "bitte die neue Programmdatei starten" (start the new program file) | You ran `kiserver install` instead of `./bin/kiserver install` |
| "dieser Motor startet nicht" (this engine does not start) | The message below gives the reason, often a missing library. The old engine stays in use |
| "ist ein Verweis nach außerhalb" (is a link to the outside) | A link in the engine folder points elsewhere. Copy the real file into it |
| "this switch is not allowed" in the engine's log | `schalter.txt` contains a name that GPUSquad does not permit |
| Page cannot be reached | Check the firewall for 8443 and 8090, then the server's address |
| "unknown host name" | Open the page with the server's address, its name, or its name with `.local` |
| Browser warns about the certificate | Set up the certificate at `http://ADDRESS:8090` |
| Setup code is wrong | It changes with every start. Take the last one |

## Cards

**A card is missing.** Check with `vulkaninfo --summary` whether the system sees it. If not, switch off, unplug, and check riser and power cables. Put the card into another slot. That tells you whether the card or the slot is to blame.

**"Card failed".** It no longer answers and may block the others. Restart the machine. If that does not help, switch it off completely and unplug it. If the same card keeps failing, swap the riser first. The kernel log then often shows `ring gfx timeout` or `ring sdma1 timeout`. A longer time limit in the driver did **not** help on our server.

**A card gets too hot.** Do both fans spin? Is the cooler seated firmly? Set a higher minimum speed. More in [Hardware](hardware.md).

**The fan speed could not be set.** The card then controls itself. On newer AMD cards, the Linux kernel has to allow the control first.

## Models

**"Does not fit".** Take a smaller version, unload other models, or see whether a card is reserved for pictures. "Not enough system memory" has nothing to do with the cards.

**"The model failed at its first computation".** The engine or a card may be the cause.

1. Are you using a patched engine together with cards from the home network? Then this is the known bug. Set the model to **only this computer** or use unmodified llama.cpp.
2. Load a different, small model onto the same card.
3. If that fails too, check riser and power cables.

**"This model did not start".** Often there was too little room on a card. Close other programs that use it. Otherwise the file is damaged or too new for your engine.

**The model writes gibberish.** Load it again, then try another version. Some models have known bugs on old cards, so look at the llama.cpp issues. Also check whether the card has a modified BIOS.

**It writes very slowly.**

- Is part of it on a computer using Wi-Fi? Use a cable.
- Is guessing ahead on? Switch it off to compare.
- Use **Measure speed** and only compare identical settings.

**Loading stands still.** GPUSquad gives up after five minutes without progress. Check the network cable and the computers involved:

```bash
cat /sys/class/net/*/speed
```

**The answer stops in mid-sentence.** The room for the conversation was full. Continue in a new one.

## Cards from the home network

| Problem | What helps |
|---|---|
| "No card helper answers there" | Is it running? `systemctl --user status kartenhelfer` on the other computer. Does the firewall there let the server through to port 50052? |
| "Address and code do not belong together" | Show the code again and copy all of it |
| "The card in the network is gone" | The other computer is off or asleep |
| "The code can no longer be read here" | Happens after moving to other hardware. Disconnect and connect again |

## Search, pictures, projects

- **The model does not search:** does the switch say "Internet on"? Is the search running? `systemctl status kiserver-suche`. Some models cannot use tools.
- **"The program for painting is missing":** see [Pictures](pictures.md).
- **A picture waits a long time:** all cards are taken, or a model is being loaded.
- **"bubblewrap is missing on this computer":** install the package `bubblewrap`.
- **"The system account could not be made":** the name may already exist. On the server: `sudo kiserver person NAME ACCOUNT`

## Something broke after an update

```bash
sudo kiserver rollback
```

You lose chats and settings made since the update. Read [Back to the previous version](installation.md#back-to-the-previous-version) first.

## Still stuck?

Open an issue with the bug template. [CONTRIBUTING.en.md](../../CONTRIBUTING.en.md) says what to include.
