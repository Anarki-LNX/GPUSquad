# Hardware for old mining cards

[Back to the overview](../../README.en.md) · [Deutsch](../de/hardware.md)

Old mining cards are interesting for AI because they offer a lot of graphics memory for little money. This page collects what we learned from our own build. It is **one** machine, and yours may behave differently.

> **Safety first.** Unplug the machine before you touch cards, risers or cables. Several cards draw several hundred watts under load. Bad cables and adapters can melt or catch fire. Do not leave a new build unattended during its first hours. If you are unsure about the electrical side, ask someone who knows.

## Our build

| Part | What we use |
|---|---|
| Cards | four Radeon RX 570 with 8 GB each |
| Processor | Intel Core i5-7600K, four cores |
| System memory | 16 GB |
| Connection | each card on a riser with a single PCIe lane |
| System | CachyOS without a desktop |
| Models | on an SSD of their own |

## How much memory is left?

What counts is the graphics memory of all cards together. GPUSquad keeps 1 GB free on each card, so an 8 GB card gives you about 7 GB. Four of them add up to roughly 28 GB for model and conversation.

More old cards bring **more room, but hardly more speed**. They compute one after another, not at the same time. [Models](models.md) explains why.

## Risers

A riser is a small adapter board with a cable that lets a graphics card sit away from the mainboard.

- **Never power risers through SATA adapters.** SATA plugs are not made for that much current. This is a fire hazard.
- Every riser gets **a plug of its own**. If it has several sockets, usually only one is meant to be used. Check its manual.
- At most **two risers on one Molex cable**.
- A single PCIe lane is enough for computing. Only loading takes longer. Expect a few minutes for large models.

In one of our slots, two different cards failed one after the other, at only 37 °C. We suspect the riser there but have not proven it. If a card keeps failing, swap riser and cable before you throw the card away.

## Power supply

- Our RX 570 cards are set to 150 watts and reported about 149 watts under load. That is the card's own reading. We have not measured what the whole machine draws from the wall.
- As a rough sum: number of cards times 150 watts, plus processor and mainboard, plus a generous reserve. Use the matching value for other cards.
- Make a **cabling plan** before you build: which plug feeds which card and which riser? Often you run out of plugs, not of watts.
- Some mainboards need an **extra power plug** once you use two or more cards. The manual says so.
- With modular power supplies, only use the cables that came with that unit. Identical plugs can be wired differently.

## Cooling and fans

Mining cards have often run for years. Check each one on its own.

- **Do both fans spin?** Look at them. The reported speed does not always help: one of our cards reported a standstill although one fan was running and only the other was broken.
- **Does the card heat up quickly?** One of ours reached 81 °C after 20 seconds because the cooler had no contact with the chip. Fresh thermal paste and a properly seated cooler help.
- For comparison: our healthy cards were between 57 and 68 °C after a minute of full load, and up to 79 °C while generating pictures.
- Leave air between the cards.

Under **Settings**, **Fans**, you choose Auto or a minimum speed of 25, 50, 75 or 100 per cent for each card. Only admins may do that.

- On older AMD cards, the speed keeps rising with the temperature. From 75 °C the fans run at full speed. This rule **only applies if you have chosen a minimum speed**. On Auto, the card decides alone.
- Newer AMD cards (from the RX 7000 series) hold the minimum themselves. The Linux kernel has to allow it.
- Fans of Nvidia cards and in laptops cannot be set.
- When the service ends, the cards control their fans again.

The overview warns you when the fan of a hot card stands still. GPUSquad does **not** switch anything off when it gets too hot. Only the card's own protection does that.

## Bring up the cards one by one

1. Install **one** card and start the machine.
2. See whether it is recognised: `vulkaninfo --summary`
3. Load a small model onto that card only and let it write for a few minutes. Watch temperature and fans.
4. Look for errors in the kernel log: `sudo journalctl -k | grep -i amdgpu`
5. Switch off, unplug, and install the next one.

Write a number on every card. When one fails, the numbers in the interface move up, and the label will help you.

## Clock, voltage and BIOS

GPUSquad changes **nothing** about clocks, voltage, power limits or the BIOS of your cards. Some mining cards still carry a modified BIOS with a high memory clock, which can cause errors in AI work. The developer of [Rosetta-Valight](https://github.com/yuyoi/Rosetta-Valight) describes such a case. If a card writes nonsense or crashes, set it back to the manufacturer's values.

## System memory

16 GB is enough to start. Some models bring a large lookup table that GPUSquad keeps in system memory. For Qwen4 35B-A3B in the UD-Q4_K_M version that is about 11 GB, which leaves little room for anything else on a 16 GB machine. If you want to generate pictures at the same time, plan for 32 GB.

## Network

A 1 Gbit/s cable is enough, also for cards of a PC or laptop. If a model loads unusually slowly, check the link speed. One of our connections ran at 10 instead of 1000 Mbit/s because of a bad cable:

```bash
cat /sys/class/net/*/speed
```
