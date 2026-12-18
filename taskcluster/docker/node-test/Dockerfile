FROM node:26.15.1-trixie-slim

VOLUME /builds/worker/checkouts
ENV SHELL=/bin/bash HOME=/builds/worker PATH="/builds/worker/.local/bin:$PATH"

RUN useradd -d /builds/worker -s /bin/bash -m worker && \
    install -d -o worker -g worker /builds/worker/artifacts && \
    apt-get update && \
    apt-get install -y --no-install-recommends ca-certificates git python3 && \
    npm install -g corepack@0.37.0 && \
    rm -rf "$HOME/.npm" /var/lib/apt/lists/*

CMD ["/bin/bash", "--login"]
