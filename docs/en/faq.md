# Frequently asked questions

[Back to the overview](../../README.en.md) · [Deutsch](../de/haeufige-fragen.md)

**Why is everything still called kiserver?**
That was the old name. You already see GPUSquad on the screen, but the command, services and folders will follow later. Existing installations have to be moved for that, and we do not want to do it in passing.

**Does it run on Windows or macOS?**
Neither the server nor the card helper does. To use it, any device with a browser is enough.

**Does it work with Docker?**
There is nothing ready-made. GPUSquad sets itself up through systemd.

**Can I use Ollama or LM Studio?**
Not as the engine, that is llama.cpp. But you can add a program with an OpenAI-compatible API as an external model. We have not tried it with these two.

**Which cards should I buy?**
We cannot recommend any, because we only know our own. More old cards give you room for larger models, but hardly more speed. Remember to count electricity, risers and the power supply.

**Do I need ROCm or CUDA?**
No. Everything is computed through Vulkan, which comes with the normal graphics driver.

**Can I mix AMD and Nvidia?**
Yes, over the home network that works for us. We have not tested both in one machine.

**Are five cards five times as fast as one?**
No. The cards compute one after another. More cards mean more room. [Models](models.md#how-a-model-gets-onto-several-cards) explains why.

**How good are the answers?**
That depends on the model. We compared only a few tasks and drew no verdict from them. The models also made arithmetic and language mistakes. Check everything that matters.

**What does the electricity cost?**
We have not measured the draw of the whole machine. Our RX 570 cards report about 149 watts each under load. It is best to measure at the wall yourself, idle and under load.

**Does my text stay at home?**
With a local model and "Internet off": yes. The full list is in [Users and security](users-and-security.md#what-leaves-your-house).

**Can I reach it when I am out?**
Not through port forwarding in the router. A VPN of your own, for example WireGuard in the router, is the better way. We have not tried it.

**Can several people work at the same time?**
Everyone has their own account and conversations. Questions to the same model are answered one after another. It has not been tried with many people.

**Does it work on a phone?**
The page opens in the browser and adapts to small screens. That has not been tested thoroughly yet.

**Does the model learn from my conversations?**
No. Models do not change through use. Projects keep knowledge in text files that the agent reads before every order.

**Do I have to load everything again after an update?**
Usually not. If the computing part changes, the update tells you beforehand.

**May I use GPUSquad for work?**
The [AGPL-3.0](../../LICENSE) does not forbid it. Mind the licences of the models. At version 0.1.0 we advise against building anything important on it.
