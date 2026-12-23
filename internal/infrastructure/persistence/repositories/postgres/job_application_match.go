package postgres

func applicantMatchJoin() string {
	// Keep one evidence row per agreement so a rating has the same weight even when
	// that agreement verifies more than one of the requested skills.
	return `CROSS JOIN LATERAL (
		WITH required_skills AS (
			SELECT ` + normalizedOpportunityColumn("posting_skill.name") + ` AS name, min(posting_skill.name) AS label
			FROM jsonb_array_elements_text(CASE WHEN jsonb_typeof(job_postings.details->'skills') = 'array'
				THEN job_postings.details->'skills' ELSE '[]'::jsonb END) AS posting_skill(name)
			GROUP BY 1
		), evidence AS (
			SELECT matching.skills, ` + passportEmployerScore + ` AS rating
			FROM work_agreements AS a
			LEFT JOIN agreement_workflows AS w ON w.contract_id = a.id
			LEFT JOIN work_collaborations AS work ON work.contract_id = a.id
			CROSS JOIN LATERAL (
				SELECT array_agg(required_skills.name) AS skills
				FROM required_skills
				WHERE required_skills.name <> '' AND EXISTS (
					SELECT 1 FROM jsonb_array_elements_text(CASE WHEN jsonb_typeof(a.terms->'skills') = 'array'
						THEN a.terms->'skills' ELSE '[]'::jsonb END) AS agreement_skill(name)
					WHERE ` + normalizedOpportunityColumn("agreement_skill.name") + ` = required_skills.name
				)
			) AS matching
			WHERE a.job_seeker_id = job_applications.job_seeker_id AND a.status = ? AND matching.skills IS NOT NULL
		), skill_points AS (
			SELECT label, CASE
				WHEN EXISTS (SELECT 1 FROM evidence WHERE required_skills.name = ANY(evidence.skills)) THEN 100
				WHEN EXISTS (
					SELECT 1 FROM jsonb_array_elements_text(CASE
						WHEN jsonb_typeof(job_seekers.skills) = 'array' THEN job_seekers.skills
						WHEN jsonb_typeof(job_seekers.interests) = 'array' THEN job_seekers.interests
						ELSE '[]'::jsonb END) AS profile_skill(name)
					WHERE ` + normalizedOpportunityColumn("profile_skill.name") + ` = required_skills.name
				) THEN 60
				ELSE 0
			END AS points
			FROM required_skills
			WHERE required_skills.name <> ''
		)
		SELECT ROUND(AVG(points))::int AS match_percent,
			(SELECT AVG(rating) FROM evidence) AS related_rating,
			COALESCE(jsonb_agg(label ORDER BY label) FILTER (WHERE points > 0), '[]'::jsonb) AS matched_skills
		FROM skill_points
	) AS applicant_match`
}
