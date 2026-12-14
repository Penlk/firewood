.PHONY: up down logs test

up:
	docker compose up --build -d --wait

down:
	docker compose down

logs:
	docker compose logs -f api worker

test:
	docker compose --profile test run --rm --build test
