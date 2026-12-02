-- Taxonomia inicial para ambientes novos: não cria skills a partir de texto
-- público, não substitui termos existentes e não resolve a fila de revisão.
-- Respeita vocabulários que já usam um destes termos como sinônimo.
with seed(term, category) as (values
  ('Python', 'Dados'), ('SQL', 'Dados'), ('Airflow', 'Dados'),
  ('PostgreSQL', 'Dados'), ('Power BI', 'Dados'), ('Excel', 'Dados'),
  ('Go', 'Backend'), ('Java', 'Backend'), ('C#', 'Backend'), ('.NET', 'Backend'),
  ('Node.js', 'Backend'), ('JavaScript', 'Web'), ('TypeScript', 'Web'),
  ('Angular', 'Frontend'), ('React', 'Frontend'),
  ('Docker', 'Infraestrutura'), ('Kubernetes', 'Infraestrutura'),
  ('AWS', 'Infraestrutura'), ('Git', 'Desenvolvimento'), ('SAP FI', 'SAP')
)
insert into skills(canonical_term, category)
select term, category from seed
where not exists (select 1 from skill_synonyms where synonym_text = term::citext)
on conflict (canonical_term) do nothing;

with aliases(canonical, synonym) as (values
  ('Go', 'Golang'), ('PostgreSQL', 'Postgres'), ('Airflow', 'Apache Airflow'),
  ('AWS', 'Amazon Web Services'), ('Node.js', 'NodeJS'),
  ('React', 'React.js'), ('C#', 'C Sharp'), ('SAP FI', 'SAP Finance')
)
insert into skill_synonyms(skill_id, synonym_text)
select s.id, a.synonym from aliases a join skills s on s.canonical_term = a.canonical::citext
where not exists (select 1 from skills where canonical_term = a.synonym::citext)
  and not exists (select 1 from skill_synonyms where synonym_text = a.synonym::citext)
on conflict (synonym_text) do nothing;
