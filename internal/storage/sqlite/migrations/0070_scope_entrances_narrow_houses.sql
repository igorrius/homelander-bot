-- A poll or questionnaire limited to a house and some of its entrances means just those entrances: drop the
-- houses that a chosen entrance belongs to. Only drafts and running ones change; finished ones keep their scope.
UPDATE polls SET houses = (
    SELECT json_group_array(h.value) FROM json_each(polls.houses) AS h
    WHERE h.value NOT IN (SELECT e.house_id FROM entrances AS e
                          WHERE e.id IN (SELECT x.value FROM json_each(polls.entrances) AS x)))
WHERE state IN ('draft', 'open') AND json_array_length(entrances) > 0 AND json_array_length(houses) > 0;

UPDATE questionnaires SET houses = (
    SELECT json_group_array(h.value) FROM json_each(questionnaires.houses) AS h
    WHERE h.value NOT IN (SELECT e.house_id FROM entrances AS e
                          WHERE e.id IN (SELECT x.value FROM json_each(questionnaires.entrances) AS x)))
WHERE state IN ('draft', 'open') AND json_array_length(entrances) > 0 AND json_array_length(houses) > 0;
