FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends djvulibre-bin antiword && rm -rf /var/lib/apt/lists/*
ENV LANG=C.UTF-8
WORKDIR /data
ENTRYPOINT ["/bin/sh"]
