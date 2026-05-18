# GopherSocial

A RESTful social network API built with Go. Users can create posts, comment, follow each other, and browse a personalized feed. Built while following a hands-on Go backend course.

## Features

- **Posts** — create, read, update (optimistic concurrency control), delete
- **Comments** — per-post comment threads
- **Users** — registration with bcrypt password hashing, follow/unfollow
- **Feed** — paginated, filterable feed of posts from followed users
- **Swagger UI** — auto-generated API docs at `/swagger/index.html`
- **Structured logging** — via `zap`

## Tech Stack

| Layer | Technology |
|---|---|
| Language | Go 1.25 |
| Router | [chi](https://github.com/go-chi/chi) |
| Database | PostgreSQL 16 |
| Migrations | [golang-migrate](https://github.com/golang-migrate/migrate) |
| Validation | [go-playground/validator](https://github.com/go-playground/validator) |
| Docs | [swaggo/swag](https://github.com/swaggo/swag) |
| Logging | [uber-go/zap](https://github.com/uber-go/zap) |

## Project Structure

```
.
├── cmd/
│   ├── api/                  # HTTP handlers, middleware, router
│   └── migrate/
│       ├── migrations/       # SQL migration files (up/down)
│       └── seed/             # Database seed script
├── docs/                     # Auto-generated Swagger files
├── internal/
│   ├── db/                   # DB connection setup
│   ├── env/                  # Environment variable helpers
│   ├── modal/                # Domain models (User, Post, Comment)
│   └── store/                # Repository layer (Postgres implementations)
└── learning_docs/            # Concept notes written during development
```

## Getting Started

### Prerequisites

- Go 1.25+
- Docker & Docker Compose
- [golang-migrate CLI](https://github.com/golang-migrate/migrate/tree/master/cmd/migrate)
- [swag CLI](https://github.com/swaggo/swag) (only if regenerating docs)

### 1. Start the database

```bash
docker-compose up -d
```

### 2. Set environment variables

Create a `.envrc` file in the project root:

```bash
export ADDR=":8080"
export DB_ADDR="postgres://admin:adminpassword@localhost:5433/social?sslmode=disable"
export DB_MIGRATOR_ADDR="postgres://admin:adminpassword@localhost:5433/social?sslmode=disable"
export ENV="development"
```

Load it:
```bash
source .envrc
```

### 3. Run migrations

```bash
make migrate-up
```

### 4. (Optional) Seed the database

```bash
make seed
```

### 5. Start the server

```bash
go run cmd/api/main.go
```

The API will be available at `http://localhost:8080`.  
Swagger UI: `http://localhost:8080/swagger/index.html`

## API Endpoints

| Method | Path | Description |
|--------|------|-------------|
| `GET` | `/v1/health` | Health check |
| `POST` | `/v1/posts` | Create a post |
| `GET` | `/v1/posts/{postID}` | Get a post with comments |
| `PATCH` | `/v1/posts/{postID}` | Update a post |
| `DELETE` | `/v1/posts/{postID}` | Delete a post |
| `GET` | `/v1/posts/feed` | Get paginated feed |
| `POST` | `/v1/posts/{postID}` | Add a comment to a post |
| `GET` | `/v1/users/{userID}` | Get a user |
| `PUT` | `/v1/users/{userID}/follow` | Follow a user |
| `DELETE` | `/v1/users/{userID}/follow` | Unfollow a user |
| `POST` | `/v1/auth/register` | Register a new user |

### Feed Query Parameters

| Param | Type | Default | Description |
|-------|------|---------|-------------|
| `limit` | int | 20 | Results per page (1–20) |
| `offset` | int | 0 | Pagination offset |
| `sort` | string | desc | `asc` or `desc` |
| `search` | string | — | Search in title & content |
| `tags` | string | — | Comma-separated tag filter |
| `since` | string | — | From date (`YYYY-MM-DD HH:MM:SS`) |
| `until` | string | — | Until date (`YYYY-MM-DD HH:MM:SS`) |

## Makefile Commands

```bash
make migrate-up          # Apply all pending migrations
make migrate-down N      # Roll back N migrations
make migration NAME      # Create a new migration file
make seed                # Seed the database
make docs                # Regenerate Swagger docs
```

## Regenerating Swagger Docs

After modifying handler annotations:

```bash
make docs
```
