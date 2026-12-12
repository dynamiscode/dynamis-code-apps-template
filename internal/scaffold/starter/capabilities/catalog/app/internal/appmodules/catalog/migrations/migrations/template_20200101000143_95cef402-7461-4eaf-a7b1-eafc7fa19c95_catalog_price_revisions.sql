CREATE TABLE catalog_price_revision_seeds (
    price_id BIGINT PRIMARY KEY,
    revision BIGINT NOT NULL
);

INSERT INTO catalog_price_revision_seeds (price_id, revision)
SELECT id, 1 FROM catalog_prices;

{{catalog_price_revision_triggers}}
