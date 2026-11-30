# Pokécole — single static binary + content, ~30 MB image.
#
# One thing to know about the voice: the .mp3 track is generated once with
# ElevenLabs (paid, see README "La voix"). So the build COPIES web/audio from the
# build context rather than generating it — and because the deployed host builds
# from a clone of the repo, that directory is committed. Build a context without
# it and the game is silent: it never falls back to a synthesized voice.
#
# Sprites are different — they are plain HTTP downloads, so the build fetches
# them itself and they never need to be committed.

# ---------------------------------------------------------------- build ------
FROM golang:1.26-alpine AS build

WORKDIR /src
COPY go.mod ./
RUN go mod download

COPY cmd/ ./cmd/
COPY internal/ ./internal/
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/pokecole ./cmd/pokecole \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/pokecontent ./cmd/pokecontent

# --------------------------------------------------------------- assets ------
FROM build AS assets

RUN apk add --no-cache ca-certificates
WORKDIR /app
COPY data/ ./data/
COPY web/ ./web/

# Fail the build on undecodable content rather than shipping it to a six-year-old.
RUN /out/pokecontent check -root /app

# Pokémon artwork, straight from PokeAPI.
RUN /out/pokecontent sprites -root /app

# -------------------------------------------------------------- runtime ------
FROM alpine:3.20

RUN apk add --no-cache ca-certificates tzdata wget \
 && adduser -D -u 10001 poke

WORKDIR /app
COPY --from=build  /out/pokecole  /usr/local/bin/pokecole
COPY --from=build  /out/pokecontent  /usr/local/bin/pokecontent
COPY --from=assets /app/data/        ./data/
COPY --from=assets /app/web/         ./web/

# var/ holds the savegame, web/audio/recorded/ the parent's own recordings.
# Both are mounted as volumes in compose; created here so a bare `docker run` works.
RUN mkdir -p var web/audio/recorded && chown -R poke:poke /app

USER poke

# No POKECOLE_* default is baked in: the binary's own defaults (":8080", the
# working directory, "/") are the right ones here, and a baked value would win
# over the POKELECTURE_* spelling an older deployment still sets. POKECOLE_NAME
# stays unset too — set, it overrides the savegame's name at every start.

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=4s --start-period=5s --retries=3 \
  CMD wget -qO- "http://127.0.0.1:8080${POKECOLE_BASE:-${POKELECTURE_BASE:-/}}api/players" >/dev/null || exit 1

CMD ["pokecole"]
