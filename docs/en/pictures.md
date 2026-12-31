# Pictures

[Back to the overview](../../README.en.md) · [Deutsch](../de/bilder.md)

GPUSquad generates pictures with **Z-Image Turbo**. The program behind it is [stable-diffusion.cpp](https://github.com/leejet/stable-diffusion.cpp). It only uses cards in the server, not cards from the home network.

## Room and time

You need either two cards with about 6 GB and 4.2 GB of free memory, or one with about 7.4 GB. So an RX 570 with 8 GB is enough if it is otherwise empty.

On two RX 570, a picture of 1024 × 1024 pixels took 226 seconds and one of 1280 × 720 pixels took 194 seconds. The cards reached up to 79 °C. Mind the cooling if you order many pictures.

## Setting it up

1. Build the program. We run commit `400a530`.

   ```bash
   git clone --recursive https://github.com/leejet/stable-diffusion.cpp
   cd stable-diffusion.cpp
   git checkout 400a530
   git submodule update --init --recursive
   cmake -B build -DCMAKE_BUILD_TYPE=Release -DSD_VULKAN=ON
   cmake --build build
   ```

2. Put together a folder with exactly these files:

   ```text
   pictures/
     sd-cli
     modelle/
       z_image_turbo-Q6_K.gguf
       Qwen3-4B-Q4_K_M.gguf
       ae.safetensors
   ```

   | File | Where from |
   |---|---|
   | `sd-cli` | from `build/bin` of stable-diffusion.cpp |
   | `z_image_turbo-Q6_K.gguf` | [leejet/Z-Image-Turbo-GGUF](https://huggingface.co/leejet/Z-Image-Turbo-GGUF), about 5.3 GB |
   | `Qwen3-4B-Q4_K_M.gguf` | [unsloth/Qwen3-4B-GGUF](https://huggingface.co/unsloth/Qwen3-4B-GGUF), about 2.5 GB. It reads your description |
   | `ae.safetensors` | about 0.3 GB. It turns the result into a visible picture. The [stable-diffusion.cpp guide](https://github.com/leejet/stable-diffusion.cpp/blob/master/docs/models/z_image.md) names the source |

   Read the licences on the respective pages.

3. Set everything up. The files are copied, which takes about 8 GB of disk space.

   ```bash
   sudo kiserver image-add PATH_TO/pictures
   ```

The picture service has no network and sees neither the database nor projects.

## Ordering a picture

1. Under **Pictures**, describe what should be visible. The painter takes every word literally. Do not write what the picture is for.
2. Choose a format: Wide (1280 × 720), Square (1024 × 1024), Tall (720 × 1280) or Banner (1536 × 640).
3. If you like, a language model works out your description. With an external model, your request goes to that provider. The painting always happens on your server.
4. Order one to four pictures. You can leave the page.

Pictures are made one after another. Everyone sees only their own. Each person can have at most 20 open orders.

The switch **Show occupational safety** adds protective clothing and fall protection according to German rules. It is meant for pictures of building sites and trades and relies entirely on the image model. Check the result yourself.

## A fixed card for pictures

Large language models often fill all cards. The picture page then asks whether a model should go or the picture should wait.

If you generate pictures often, an admin can keep a card free under **Settings, Card for pictures**. Language models then have less room.

## Switching pictures off

An admin can switch off pictures under **Settings, Modules**. The menu item then disappears for everybody, the picture program ends and a reserved card is free for language models. When something is being painted, the page asks first. The picture in progress and waiting orders begin again as soon as you switch pictures back on. Finished pictures, picture models and the choice of the card stay.

The pictures are stored in `/var/lib/kiserver` and are part of the backup.
