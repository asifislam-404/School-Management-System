ALTER TABLE users
  ADD COLUMN account_id VARCHAR(80) NULL,
  ADD CONSTRAINT unique_account_id UNIQUE (account_id);
