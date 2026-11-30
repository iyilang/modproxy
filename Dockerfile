FROM ubuntu:24.04 AS build
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates curl git build-essential && rm -rf /var/lib/apt/lists/*
RUN curl -fsSL https://raw.githubusercontent.com/iyilang/iyi/v0.22.0/install.sh | IYI_VERSION=0.22.0 IYI_PREFIX=/opt/iyi sh
ENV PATH=/opt/iyi/bin:$PATH
WORKDIR /src
COPY . .
RUN iyi build modproxy.iyi -o /modproxy

FROM ubuntu:24.04
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates git && rm -rf /var/lib/apt/lists/* && useradd --system --uid 10001 app
COPY --from=build /modproxy /usr/local/bin/modproxy
WORKDIR /app
COPY --from=build /src/corpus.txt /app/corpus.txt
USER 10001
ENTRYPOINT ["/usr/local/bin/modproxy"]
