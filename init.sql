-- ================================================
--  init.sql  – создание таблиц и ограничений
-- ================================================

-- журнал смоделированных сделок
CREATE TABLE IF NOT EXISTS arbitrage_logs (
                                              id           SERIAL PRIMARY KEY,
                                              created_at   TIMESTAMP       DEFAULT CURRENT_TIMESTAMP,
                                              exchange_buy TEXT     NOT NULL,
                                              exchange_sell TEXT    NOT NULL,
                                              symbol       TEXT     NOT NULL,
                                              price_buy    DOUBLE PRECISION NOT NULL,
                                              price_sell   DOUBLE PRECISION NOT NULL,
                                              spread       DOUBLE PRECISION NOT NULL,
                                              quantity     DOUBLE PRECISION NOT NULL,
                                              profit       DOUBLE PRECISION NOT NULL
);

-----------------------------------------------------------------
-- поток котировок / событий (цена, ошибки и т.д.)
-----------------------------------------------------------------
CREATE TABLE IF NOT EXISTS logs (
                                    id         SERIAL PRIMARY KEY,
                                    exchange   TEXT NOT NULL,
                                    symbol     TEXT NOT NULL,
                                    price      DOUBLE PRECISION,
                                    event_type TEXT NOT NULL,             -- price_update | error | …
                                    message    TEXT,
                                    updated_at TIMESTAMP NOT NULL DEFAULT NOW(),

    -- единственный уникальный ключ – чтобы на одной бирже
    -- не было дублей по конкретному событию для одной монеты
    UNIQUE (exchange, symbol, event_type)
    );

-- дополнительный НЕуникальный индекс: ускоряет выборки/фильтры,
-- но не влияет на UPSERT
CREATE INDEX IF NOT EXISTS idx_logs_exchange_symbol_time
    ON logs (exchange, symbol, updated_at DESC);
