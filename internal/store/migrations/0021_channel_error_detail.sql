-- last_error is a sentence for people; the technical text of the service stands apart from it.
ALTER TABLE notification_channels ADD COLUMN last_error_detail TEXT NOT NULL DEFAULT '';
