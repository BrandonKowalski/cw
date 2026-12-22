# cw

I wanted my FLAC library on my iPod without babysitting a GUI. iOpenPod got too bloated for that, so I wrote this.

cw mirrors a folder of FLACs onto a stock-firmware 5th gen iPod (mine has an iFlash card). It transcodes to ALAC, copies the files over, writes the iTunesDB and cover art, and deletes whatever isn't in the folder anymore. It shows you the plan before it touches anything.

## Install

```
brew install ffmpeg
go install github.com/BrandonKowalski/cw/cmd/cw@latest
```

## Config

`~/.config/cw/config.toml`

```toml
library = "~/Music"
jobs = 8
track_warn_threshold = 20000
```

Everything is optional. `jobs` defaults to your core count. Flags override the file.

## Use

```
cw diff          show what a sync would do
cw sync          show the plan, ask, then do it
cw sync -y       skip the question
cw sync -j 4     transcode four at a time
cw info          what's on the iPod
```

`--library` and `--device` work on all of them if you don't want to use the config or have more than one iPod plugged in.

## How it works

- The folder is the source of truth. Add a FLAC, it gets uploaded. Delete one, it gets deleted from the iPod. Move or rename one, it gets deleted and uploaded again.
- Fix a tag or swap cover art and only the database entry changes. Change the audio and the track gets re-encoded.
- Anything over 16-bit or 48 kHz gets brought down to what the iPod can play. CD-quality files stay bit-perfect.
- cw keeps its own record on the iPod at `iPod_Control/cw/state.json` and rebuilds the iTunesDB from it every sync. Your library never gets written to.
- The first sync on an iPod that already has music wipes it and starts fresh.
- If a sync gets interrupted, the next one cleans up after it. Still, eject the iPod before you unplug it.
- It refuses to run if your library folder is empty, so an unmounted drive won't wipe your iPod.

## What it doesn't do

No playlists, no play counts or ratings, no podcasts or video, and no iPods other than the 5th gen. I don't need any of that.
