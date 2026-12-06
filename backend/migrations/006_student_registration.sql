ALTER TABLE users
  MODIFY COLUMN email VARCHAR(254) NULL,
  ADD COLUMN registration_number VARCHAR(80) NULL,
  ADD CONSTRAINT unique_registration_number UNIQUE (registration_number);
