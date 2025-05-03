up:
	docker-compose up --build -d

down:
	docker-compose down

logs:
	docker-compose logs -f --tail=100

restart:
	docker-compose down && docker-compose up --build -d

backend:
	docker-compose exec arbitrage-bot sh

frontend:
	docker-compose exec arbitrage-frontend sh
