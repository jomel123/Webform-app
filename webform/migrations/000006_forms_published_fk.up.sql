ALTER TABLE forms
    ADD CONSTRAINT fk_forms_published_version
    FOREIGN KEY (published_version_id) REFERENCES form_versions(id);
