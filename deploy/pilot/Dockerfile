FROM nginx:1.30.6-alpine@sha256:970364228b1e4f932abc22d321932816782cca8a20b85a77552a7cfe9acfb3b5
ARG REVISION
LABEL org.opencontainers.image.revision=$REVISION
COPY api worker hash-password /opt/infralink/
COPY web /opt/infralink/web
COPY nginx.conf /etc/nginx/nginx.conf
