# Models and how they are spread

[Back to the overview](../../README.en.md) · [Deutsch](../de/modelle.md)

## A few words first

| Word | Meaning |
|---|---|
| **Model** | A large file of numbers from which the program computes text |
| **Token** | A piece of a word. Models read and write token by token |
| **Layer** | A model consists of many computing stages in a row, often 30 to 60 |
| **Quantisation** | The same model shrunk to a different degree, for example `Q4_K_M` |
| **Engine** | llama.cpp, the program that runs the models |
| **Conversation length** | How many tokens the model can keep in view, questions and answers together. Often called context |

## Which model fits?

Files must be in the **GGUF** format. The name tells you the essentials, for example `35B-A3B` and `Q4_K_M`:

- **35B** means 35 billion numbers (parameters). More can do more but needs more room.
- **A3B** means only 3 billion of them take part in each token. On old cards, such models are much faster than equally large ones without this suffix.
- **Q4** means every number is shrunk to about 4 bits. Lower values save room and cost quality. `Q4_K_M` is a good place to start.

GPUSquad works out before loading whether a model fits. It counts the model, the conversation, free system memory and everything already on the cards.

| Display | Meaning |
|---|---|
| **Fits** | enough room |
| **Tight** | works, but little is left |
| **Does not fit** | the reason is shown next to it |
| **Unknown** | a card does not report its memory |
| **Swap needed** | a loaded model would have to go, you are asked first |

Only admins can download and delete models. Anyone can load them. You can also copy a GGUF file into `/srv/kiserver/modelle` by hand. It shows up by itself after a moment.

Only load models from sources you trust. A crafted file could exploit a hole in the engine.

## How a model gets onto several cards

Think of a relay race. Card 1 computes the first layers and hands a small intermediate result to card 2, which computes the next layers, and so on. The baton travels through all cards once for every single token.

It follows that:

- **More cards mean more room, not more speed.** While one computes, the others wait.
- Every handover costs a little time. GPUSquad therefore uses as few cards as it can. A model that fits on one card gets only one.
- A fast card should get many layers.

If you drag a model onto a particular card, the spreading starts there. The cable in the overview shows where the layers will land while you are still dragging.

## The last step

After the last layer, the model scores every word it knows. This **last step** produces a lot of data, about one megabyte per token. If it ran on a card in the home network, all of that would have to go through the network cable each time.

So when all layers sit on cards in the network, GPUSquad puts just this one step on a card in the server. Together with a processor that no longer drops into power saving, this took Qwen4 from about 32 to between 41 and 45 tokens per second on our setup. The conversation lengths differed between those runs, so it is not a clean comparison.

You can see it in the overview: one card in the server then holds only a tiny piece of the model.

## Conversation length

Every token the model remembers takes room on the cards. When loading, GPUSquad tries **65,536, 32,768 and 16,384 tokens** and takes the longest that fits without extra cards. If none does, it stays at 8,192. You cannot set this yourself yet.

The interface tells you when a conversation is full. Then start a new one or split the task. This mostly affects models that think for a long time before answering, because thinking counts too.

## Guessing ahead

Some models have an extra layer that guesses the next token before it has been computed. The cards then check both together. If the guess was right, one token is saved. If not, the effort was wasted. The technical name is MTP.

For suitable models an admin can set **Guessing ahead** to off, 1 or 2. It takes effect the next time the model is loaded.

- Start with 1 and then use **Measure speed**. It can get faster or slower.
- It only works with cards in the server. Over the network we got just 2.1 tokens per second, so it is blocked there.

## All cards or only this computer?

If you have connected cards from the home network, each model offers the choice **Cards: all** or **only this computer**. With the latter, the card in the PC stays free and guessing ahead becomes possible.

## A faster engine for old cards

[Rosetta-Valight](https://github.com/yuyoi/Rosetta-Valight) by yuyoi (MIT licence) contains compute programs written for old Radeon cards of the Polaris generation, plus a patch for llama.cpp b13494. This is **someone else's work and not part of GPUSquad**. It made Qwen4 a lot faster on our four RX 570 cards, see [Measurements](../../README.en.md#measurements).

Our finished engine folder is not in this repository. It also contains a small change of our own that lets the card choose the next token even when the model may use tools such as the web search. Without it the chat is somewhat slower, on our setup about 32 to 34 instead of 38 to 47 tokens per second.

Here is how to build one yourself. **We put this sequence together from the Valight instructions and our own code, but have not run it through from start to finish.** The [instructions in that project](https://github.com/yuyoi/Rosetta-Valight/blob/main/llama_b13494/README.md) take precedence.

```bash
git clone https://github.com/yuyoi/Rosetta-Valight
cd Rosetta-Valight/llama_b13494
git clone --depth 1 --branch b13494 https://github.com/ggml-org/llama.cpp
cd llama.cpp
patch -p1 < ../valight_b13494.patch
cmake -B build -DCMAKE_BUILD_TYPE=Release -DGGML_VULKAN=ON
cmake --build build -j --target llama-server
cd ../../kernels
./build.sh
```

Then put everything into one folder:

```bash
cd ..
mkdir motor
cp -a llama_b13494/llama.cpp/build/bin/. motor/
cp -a kernels motor/kernels
```

GPUSquad reads the switches from a file called `schalter.txt` next to `llama-server`. `FOLDER` stands for that folder itself. An example with switches from the Valight instructions:

```text
# Example, please compare with the Valight instructions
GGML_VK_VALIGHT=FOLDER/kernels
GGML_VK_LIGHT_BARRIER=1
GGML_VK_XDEV_ASYNC=1
GGML_VK_XDEV_GSYNC=1
GGML_VK_GS_FLIP=1
GGML_VK_QIN=1
```

Only names starting with `GGML_VK_` or `LLAMA_MTP_` are allowed, plus `LLAMA_SCHED2`, `LLAMA_TOOLS_FREE` and `RADV_PERFTEST`. The engine does not start with any other name. `LLAMA_TOOLS_FREE` only does something with our own change.

```bash
sudo kiserver engine-add PATH_TO/Rosetta-Valight/motor
```

**What to watch out for:**

- **Leave out the switch `LLAMA_SCHED2` when cards from the home network help.** With it, Qwen4 crashed at the first token on our setup. Without it, one long run with a network card was clean. Nothing beyond that has been tried.
- The patch is large. Its developer tested it with one model on RX 470 cards only. We measured it only with Qwen4 on four RX 570.
- After two crashes of a card, the whole machine can hang until you cut the power. Try it while you are next to it.
- To go back, set up the old engine again with `engine-add`. Earlier versions are kept in `/srv/kiserver/motoren`.

In four test questions, our answers were identical character for character with and without the speed-up. The developer does not promise that for every case.

## Chat, search and calculation

Every loaded model that understands tools can calculate exactly and tell the time in the chat. If the switch says **Internet on** and the [search is set up](installation.md#web-search-for-the-chat-optional), it can also search and read pages. You see every step and the sources.

The search words then go to search engines. The model only opens a page if you named its address, or if it appeared in a search result or on a page it has already read.

If several people ask the same model at once, there is a queue. An answer keeps going even when you leave the page.

In **Team** mode, two to six models answer independently and one sums up. They cannot search or calculate there.

> Models make mistakes and invent things. Check everything that matters.

## External models

Under **Models, External**, an admin can add OpenAI, Anthropic or other providers with an OpenAI-compatible API. What you write then goes to that provider. The chat shows this and never picks an external model by itself.

Anyone can sign in with their own ChatGPT plan. Nobody else can use it. This route has barely been tried, and OpenAI's terms apply.

## Access for other programs

Under **Keys** you create a separate key for each program, for example an editor or your home automation. It is shown only once. The address is `https://192.168.1.50:8443/v1`, with your server's address. The program has to trust your server's certificate.

```bash
curl --cacert kiserver.crt https://192.168.1.50:8443/v1/models \
  -H "Authorization: Bearer YOUR_KEY"
```

There are `/v1/models` and `/v1/chat/completions`, both for loaded models.
