FROM node:22-alpine AS build
WORKDIR /workspace
ARG VITE_LOCAL_ANALYTICS=false
ARG VITE_ADMIN_AUTH_MODE=local
ENV VITE_LOCAL_ANALYTICS=$VITE_LOCAL_ANALYTICS
ENV VITE_ADMIN_AUTH_MODE=$VITE_ADMIN_AUTH_MODE
COPY frontend/package*.json ./frontend/
RUN cd frontend && npm ci
COPY frontend ./frontend
RUN cd frontend && npm run build

FROM nginx:1.27-alpine
COPY infrastructure/nginx/nginx.conf /etc/nginx/templates/default.conf.template
COPY infrastructure/docker/validate-intake-token.sh /docker-entrypoint.d/05-validate-intake-token.sh
RUN chmod +x /docker-entrypoint.d/05-validate-intake-token.sh
COPY --from=build /workspace/frontend/dist /usr/share/nginx/html
EXPOSE 80
