# Stage 1 — build React app
FROM node:20-alpine as builder

WORKDIR /app

COPY ./frontend/package*.json ./
RUN npm install

COPY frontend/ ./
RUN npm run build

# Stage 2 — run nginx
FROM nginx:alpine

COPY --from=builder /app/build /usr/share/nginx/html
COPY ./frontend/nginx.conf /etc/nginx/nginx.conf

EXPOSE 80
CMD ["nginx", "-g", "daemon off;"]
