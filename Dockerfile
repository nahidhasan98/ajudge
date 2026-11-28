# syntax=docker/dockerfile:1

FROM golang:1.25-alpine

WORKDIR /app

COPY . .

# RUN go mod download

RUN go build -o ajudge .

EXPOSE 6001

CMD [ "/app/ajudge" ]

