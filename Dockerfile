FROM alpine:3.23
LABEL description="Greedy, a personal readinglist"

# ca-certificates: needed to do GETs through https
# the app runs as an unprivileged user that owns the data directory
RUN apk add --no-cache tzdata ca-certificates \
    && addgroup -S -g 10001 greedy \
    && adduser -S -D -H -u 10001 -G greedy greedy \
    && mkdir -p /greedy-data \
    && chown greedy:greedy /greedy-data

# add binary
COPY bin/greedy /greedy

USER greedy
WORKDIR /greedy-data
EXPOSE 8080
CMD ["/greedy"]
