# Step 1: build the Go program
FROM golang:1.24-alpine AS build
WORKDIR /app/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ .
RUN go build -o server .

# Step 2: a small image that only runs the program
FROM alpine:3.20
WORKDIR /app/backend
COPY --from=build /app/backend/server .
COPY frontend/ /app/frontend/
COPY database/ /app/database/
EXPOSE 8080
CMD ["./server"]
