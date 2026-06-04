run:
	go run ./internal

test:
	go test ./...

test-cache:
	go clean -testcache && go test ./...

