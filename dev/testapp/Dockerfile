FROM alpine:3.21
ARG VERSION=dev
RUN echo "$VERSION" > /version
CMD ["sh", "-c", "echo starting APP_VERSION=$(cat /version); exec sleep infinity"]
