package database

import "example.com/dynamis-code/apps-template/internal/platform/config"

func workspaceCurrenciesRevisionTriggers(driver config.DatabaseDriver) string {
	if driver == config.Postgres {
		return `CREATE FUNCTION workspace_currencies_revision_fn() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF TG_OP <> 'INSERT' THEN
				UPDATE workspaces SET currency_revision = currency_revision + 1 WHERE id = OLD.workspace_id;
			END IF;
			IF TG_OP = 'INSERT' OR (TG_OP = 'UPDATE' AND NEW.workspace_id IS DISTINCT FROM OLD.workspace_id) THEN
				UPDATE workspaces SET currency_revision = currency_revision + 1 WHERE id = NEW.workspace_id;
			END IF;
			IF TG_OP = 'DELETE' THEN RETURN OLD; END IF;
			RETURN NEW;
		END;
		$$;
		CREATE TRIGGER workspace_currencies_revision AFTER INSERT OR UPDATE OR DELETE ON workspace_currencies
		FOR EACH ROW EXECUTE FUNCTION workspace_currencies_revision_fn();`
	}
	return `CREATE TRIGGER workspace_currencies_revision_insert AFTER INSERT ON workspace_currencies
	BEGIN UPDATE workspaces SET currency_revision = currency_revision + 1 WHERE id = NEW.workspace_id; END;
	CREATE TRIGGER workspace_currencies_revision_update AFTER UPDATE ON workspace_currencies
	BEGIN UPDATE workspaces SET currency_revision = currency_revision + 1 WHERE id IN (OLD.workspace_id, NEW.workspace_id); END;
	CREATE TRIGGER workspace_currencies_revision_delete AFTER DELETE ON workspace_currencies
	BEGIN UPDATE workspaces SET currency_revision = currency_revision + 1 WHERE id = OLD.workspace_id; END;`
}

func managedLimitsRevisionTriggers(driver config.DatabaseDriver) string {
	if driver == config.Postgres {
		return `CREATE FUNCTION managed_limits_revision_fn() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF TG_OP <> 'INSERT' THEN
				INSERT INTO managed_limits_revision (workspace_id, revision) VALUES (OLD.workspace_id, 1)
				ON CONFLICT (workspace_id) DO UPDATE SET revision = managed_limits_revision.revision + 1;
			END IF;
			IF TG_OP = 'INSERT' OR (TG_OP = 'UPDATE' AND NEW.workspace_id IS DISTINCT FROM OLD.workspace_id) THEN
				INSERT INTO managed_limits_revision (workspace_id, revision) VALUES (NEW.workspace_id, 1)
				ON CONFLICT (workspace_id) DO UPDATE SET revision = managed_limits_revision.revision + 1;
			END IF;
			IF TG_OP = 'DELETE' THEN RETURN OLD; END IF;
			RETURN NEW;
		END;
		$$;
		CREATE TRIGGER managed_limits_revision_change AFTER INSERT OR UPDATE OR DELETE ON managed_workspace_limits
		FOR EACH ROW EXECUTE FUNCTION managed_limits_revision_fn();`
	}
	return `CREATE TRIGGER managed_limits_revision_insert AFTER INSERT ON managed_workspace_limits
	BEGIN INSERT INTO managed_limits_revision (workspace_id, revision) VALUES (NEW.workspace_id, 1)
	ON CONFLICT (workspace_id) DO UPDATE SET revision = revision + 1; END;
	CREATE TRIGGER managed_limits_revision_update AFTER UPDATE ON managed_workspace_limits
	BEGIN
		INSERT INTO managed_limits_revision (workspace_id, revision) VALUES (OLD.workspace_id, 1)
		ON CONFLICT (workspace_id) DO UPDATE SET revision = revision + 1;
		INSERT INTO managed_limits_revision (workspace_id, revision) SELECT NEW.workspace_id, 1 WHERE NEW.workspace_id <> OLD.workspace_id
		ON CONFLICT (workspace_id) DO UPDATE SET revision = revision + 1;
	END;
	CREATE TRIGGER managed_limits_revision_delete AFTER DELETE ON managed_workspace_limits
	BEGIN INSERT INTO managed_limits_revision (workspace_id, revision) VALUES (OLD.workspace_id, 1)
	ON CONFLICT (workspace_id) DO UPDATE SET revision = revision + 1; END;`
}

func managedFeatureRevisionTriggers(driver config.DatabaseDriver) string {
	if driver == config.Postgres {
		return `CREATE FUNCTION managed_feature_revision_fn() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF TG_OP <> 'INSERT' THEN
				INSERT INTO managed_feature_revisions (workspace_id, feature, revision) VALUES (OLD.workspace_id, OLD.feature, 1)
				ON CONFLICT (workspace_id, feature) DO UPDATE SET revision = managed_feature_revisions.revision + 1;
			END IF;
			IF TG_OP = 'INSERT' OR (TG_OP = 'UPDATE' AND (NEW.workspace_id, NEW.feature) IS DISTINCT FROM (OLD.workspace_id, OLD.feature)) THEN
				INSERT INTO managed_feature_revisions (workspace_id, feature, revision) VALUES (NEW.workspace_id, NEW.feature, 1)
				ON CONFLICT (workspace_id, feature) DO UPDATE SET revision = managed_feature_revisions.revision + 1;
			END IF;
			IF TG_OP = 'DELETE' THEN RETURN OLD; END IF;
			RETURN NEW;
		END;
		$$;
		CREATE TRIGGER managed_feature_revision_change AFTER INSERT OR UPDATE OR DELETE ON managed_feature_restrictions
		FOR EACH ROW EXECUTE FUNCTION managed_feature_revision_fn();`
	}
	return `CREATE TRIGGER managed_feature_revision_insert AFTER INSERT ON managed_feature_restrictions
	BEGIN INSERT INTO managed_feature_revisions (workspace_id, feature, revision) VALUES (NEW.workspace_id, NEW.feature, 1)
	ON CONFLICT (workspace_id, feature) DO UPDATE SET revision = revision + 1; END;
	CREATE TRIGGER managed_feature_revision_update AFTER UPDATE ON managed_feature_restrictions
	BEGIN
		INSERT INTO managed_feature_revisions (workspace_id, feature, revision) VALUES (OLD.workspace_id, OLD.feature, 1)
		ON CONFLICT (workspace_id, feature) DO UPDATE SET revision = revision + 1;
		INSERT INTO managed_feature_revisions (workspace_id, feature, revision)
		SELECT NEW.workspace_id, NEW.feature, 1 WHERE NEW.workspace_id <> OLD.workspace_id OR NEW.feature <> OLD.feature
		ON CONFLICT (workspace_id, feature) DO UPDATE SET revision = revision + 1;
	END;
	CREATE TRIGGER managed_feature_revision_delete AFTER DELETE ON managed_feature_restrictions
	BEGIN INSERT INTO managed_feature_revisions (workspace_id, feature, revision) VALUES (OLD.workspace_id, OLD.feature, 1)
	ON CONFLICT (workspace_id, feature) DO UPDATE SET revision = revision + 1; END;`
}

func catalogPriceRevisionTriggers(driver config.DatabaseDriver) string {
	if driver == config.Postgres {
		return `CREATE FUNCTION catalog_price_advance_revision() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			INSERT INTO catalog_price_revision_seeds (price_id, revision) VALUES (NEW.id, 1)
			ON CONFLICT (price_id) DO UPDATE SET revision = catalog_price_revision_seeds.revision + 1;
			RETURN NEW;
		END;
		$$;
		CREATE TRIGGER catalog_price_revision_advance AFTER INSERT OR UPDATE ON catalog_prices
		FOR EACH ROW EXECUTE FUNCTION catalog_price_advance_revision();`
	}
	return `CREATE TRIGGER catalog_price_revision_insert AFTER INSERT ON catalog_prices
	BEGIN INSERT INTO catalog_price_revision_seeds (price_id, revision) VALUES (NEW.id, 1)
	ON CONFLICT (price_id) DO UPDATE SET revision = revision + 1; END;
	CREATE TRIGGER catalog_price_revision_update AFTER UPDATE ON catalog_prices
	BEGIN INSERT INTO catalog_price_revision_seeds (price_id, revision) VALUES (NEW.id, 1)
	ON CONFLICT (price_id) DO UPDATE SET revision = revision + 1; END;`
}
