.PHONY: build-ui build-backend build clean run dev-ui dev-backend install

# Build everything
build: build-ui build-backend

# Build the React UI
build-ui:
	@echo "Building React UI..."
	cd ui && yarn build

# Build the Go backend with embedded UI
build-backend: build-ui
	@echo "Building Go backend..."
	go build -o bin/dummyif main.go

# Clean build artifacts
clean:
	@echo "Cleaning build artifacts..."
	rm -rf ui/dist
	rm -rf bin
	go clean

# Run the production build (requires sudo)
run: build
	@echo "Starting DummyIF (requires sudo)..."
	sudo ./bin/dummyif

# Development mode - run UI dev server
dev-ui:
	@echo "Starting Vite dev server..."
	cd ui && yarn dev

# Development mode - run backend with DEV_MODE=true
dev-backend:
	@echo "Starting Go backend in dev mode (requires sudo)..."
	DEV_MODE=true GIN_MODE=debug sudo -E go run main.go

# Install dependencies
install:
	@echo "Installing Go dependencies..."
	go mod download
	@echo "Installing UI dependencies..."
	cd ui && yarn install

# Help
help:
	@echo "DummyIF Makefile Commands:"
	@echo "  make install      - Install all dependencies"
	@echo "  make build        - Build UI and backend"
	@echo "  make build-ui     - Build only the React UI"
	@echo "  make build-backend - Build only the Go backend (includes UI build)"
	@echo "  make clean        - Clean build artifacts"
	@echo "  make run          - Run production build (requires sudo)"
	@echo "  make dev-ui       - Run UI dev server (port 5173)"
	@echo "  make dev-backend  - Run backend in dev mode (port 8080, requires sudo)"
	@echo ""
	@echo "Development workflow:"
	@echo "  1. Terminal 1: make dev-ui"
	@echo "  2. Terminal 2: make dev-backend"
	@echo "  3. Open http://localhost:8080/ui (proxies to Vite)"
	@echo ""
	@echo "Production workflow:"
	@echo "  1. make build"
	@echo "  2. sudo ./bin/dummyif"
	@echo "  3. Access:"
	@echo "     - UI:      http://localhost:8080/ui"
	@echo "     - API:     http://localhost:8080/api"
	@echo "     - MCP SSE: http://localhost:8080/sse"
	@echo ""
	@echo "Custom port:"
	@echo "  sudo ./bin/dummyif -p 3000"
