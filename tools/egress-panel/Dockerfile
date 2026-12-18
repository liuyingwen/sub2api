FROM teddysun/xray@sha256:b3e117b834878d1e12f91e7b16270db104c2f0e5f0effbc0ece9088c473b5393
RUN apk add --no-cache openssh-client
COPY egress-panel /usr/local/bin/egress-panel
ENTRYPOINT ["/usr/local/bin/egress-panel"]
