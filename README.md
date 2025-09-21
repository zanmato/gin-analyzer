# Gin Analyzer

A command-line tool that analyzes Go web applications built with the Gin framework and generates TypeScript interfaces and Vue.js composables for each route group.

## Overview

Gin Analyzer parses your Gin application's source code to extract route definitions, handler functions, and data structures. It then generates:

- **TypeScript interfaces** for request/response types
- **Vue composables** for API calls (e.g., `useProductApi`, `useUserApi`)
- **Cross-package imports** with automatic conflict resolution

## Features

- 🔍 **Route Analysis**: Automatically discovers Gin routes and their handlers
- 📝 **Type Generation**: Creates TypeScript interfaces from Go structs
- 🎯 **Smart Filtering**: Only generates interfaces for referenced types
- 🔗 **Nested References**: Properly handles nested struct dependencies
- 📦 **Cross-Package Support**: Resolves import conflicts with prefixed naming
- 🔢 **Enum Support**: Converts Go constants to TypeScript enums
- ⚡ **Vue Composables**: Generates ready-to-use API composables

## Installation

```bash
go install github.com/zanmato/gin-analyzer@latest
```

## Usage

### Basic Usage

```bash
gin-analyzer [flags] <router-file>
```

### Example

```bash
gin-analyzer \
  --composables-dir ./frontend/composables \
  --interfaces-dir ./frontend/types \
  --strip-route-prefix /api \
  --project-root /path/to/your/project \
  cmd/server/routes.go
```

### Command-Line Flags

| Flag | Description | Default |
|------|-------------|---------|
| `--composables-dir` | Output directory for Vue composables | `./generated/composables` |
| `--interfaces-dir` | Output directory for TypeScript interfaces | `./generated/interfaces` |
| `--strip-route-prefix` | Remove prefix from route paths | (none) |
| `--project-root` | Root directory of your Go project | (current directory) |

## Generated Output

### TypeScript Interfaces

```typescript
// interfaces/user.interfaces.ts
export interface User {
  id: string;
  name: string;
  email: string;
  profile?: UserProfile;
}

export interface CreateUserRequest {
  name: string;
  email: string;
}
```

### Vue Composables

```typescript
// composables/useUserApi.ts
import { ref } from 'vue'
import type { User, CreateUserRequest } from '@/interfaces/user.interfaces'

export function useUserApi() {
  const loading = ref(false)
  const error = ref<ApiError | null>(null)

  const getUsers = apiRequest<User[]>(loading, error, 'GET', '/users')
  const createUser = (data: CreateUserRequest) =>
    apiRequest<User>(loading, error, 'POST', '/users', { body: data })

  return {
    loading,
    error,
    getUsers,
    createUser
  }
}
```

## Development

### Running Tests

```bash
go test ./internal/...
```

### Building

```bash
go build -o gin-analyzer main.go
```

### Project Structure

```
gin-analyzer/
├── main.go                    # CLI entry point
├── internal/
│   ├── parser/               # Go AST parsing logic
│   │   ├── parser.go
│   │   ├── project_parser.go
│   │   └── types.go
│   └── vuegenerator/         # TypeScript/Vue generation
│       ├── generator.go
│       ├── interface_generator.go
│       ├── composable_generator.go
│       ├── types.go
│       └── templates/        # Embedded templates
└── generated/                # Example output
```

## Contributing

1. Fork the repository
2. Create a feature branch
3. Add tests for new functionality
4. Ensure all tests pass
5. Submit a pull request

## License

MIT License - see LICENSE file for details.
