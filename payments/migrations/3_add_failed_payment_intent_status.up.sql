ALTER TABLE payment_intents
    DROP CONSTRAINT payment_intents_status_check,
    ADD CONSTRAINT payment_intents_status_check
        CHECK (status IN ('requires_payment_method', 'processing', 'succeeded', 'canceled', 'failed'));
