// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.
package cli

import (
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/spf13/cobra"
)

type haloReportField struct{ flag, wire, kind, description string }

// These are the writable AnalyzerProfile fields that the previous CLI exposed
// individually under --pdftemplate-report. Keep vendor casing on the wire.
var haloReportFields = []haloReportField{
	{"canupdate", "_canupdate", "bool", "Canupdate"},
	{"check-prompt", "_check_prompt", "bool", "Check prompt"},
	{"do-ai-analysis", "_do_ai_analysis", "bool", "Do ai analysis"},
	{"json-generate", "_json_generate", "bool", "Json generate"},
	{"loadreportonly", "_loadreportonly", "bool", "Loadreportonly"},
	{"print-generate", "_print_generate", "bool", "Print generate"},
	{"print-preview", "_print_preview", "bool", "Print preview"},
	{"refreshforecast", "_refreshforecast", "bool", "Refreshforecast"},
	{"run-prompt", "_run_prompt", "bool", "Run prompt"},
	{"testchart", "_testchart", "bool", "Testchart"},
	{"testonly", "_testonly", "bool", "Testonly"},
	{"warning", "_warning", "string", "Warning"},
	{"xls-generate", "_xls_generate", "bool", "Xls generate"},
	{"access-control", "access_control", "json", "Access control"},
	{"access-control-level", "access_control_level", "int32", "Access control level"},
	{"ai-analysis", "ai_analysis", "string", "Ai analysis"},
	{"ai-analysis-generation-datetime", "ai_analysis_generation_datetime", "string", "Ai analysis generation datetime"},
	{"ai-prompt", "ai_prompt", "string", "Ai prompt"},
	{"ai-runid", "ai_runid", "string", "Ai runid"},
	{"ai-threadid", "ai_threadid", "string", "Ai threadid"},
	{"ai-user-prompt", "ai_user_prompt", "string", "Ai user prompt"},
	{"alreadyconverted", "alreadyconverted", "bool", "Alreadyconverted"},
	{"apiquery-id", "apiquery_id", "decimal-int32", "Apiquery id"},
	{"apply-query-builder-perms", "apply_query_builder_perms", "bool", "Apply query builder perms"},
	{"asset-id", "asset_id", "decimal-int32", "Asset id"},
	{"available-columns", "available_columns", "json", "Available columns"},
	{"availablefields", "availablefields", "string", "Availablefields"},
	{"average", "average", "bool", "Average"},
	{"averageaspercentage", "averageaspercentage", "bool", "Averageaspercentage"},
	{"bookmarked", "bookmarked", "bool", "Bookmarked"},
	{"builtinid", "builtinid", "bool", "Builtinid"},
	{"canbeaccessedbyallusers", "canbeaccessedbyallusers", "bool", "Canbeaccessedbyallusers"},
	{"chart-base64", "chart_base64", "string", "Chart base64"},
	{"chart-carry-forward", "chart_carry_forward", "bool", "Chart carry forward"},
	{"chart-comparison", "chart_comparison", "int32", "Chart comparison"},
	{"chart-padding", "chart_padding", "int32", "Chart padding"},
	{"charttitle", "charttitle", "string", "Charttitle"},
	{"charttype", "charttype", "int32", "Charttype"},
	{"client", "client", "string", "Client"},
	{"client-id", "client_id", "decimal-int32", "Client id"},
	{"client-page-size", "client_page_size", "int32", "Client page size"},
	{"colourpallette", "colourpallette", "string", "Colourpallette"},
	{"colours", "colours", "json", "Colours"},
	{"columns", "columns", "json", "Columns"},
	{"conditions", "conditions", "json", "Conditions"},
	{"consignment-id", "consignment_id", "decimal-int32", "Consignment id"},
	{"contract-id", "contract_id", "decimal-int32", "Contract id"},
	{"count", "count", "bool", "Count"},
	{"created-by", "created_by", "int32", "Created by"},
	{"csv-attachment-id", "csv_attachment_id", "decimal-int32", "Csv attachment id"},
	{"csv-attachment-link", "csv_attachment_link", "string", "Csv attachment link"},
	{"currency-symbol", "currency_symbol", "string", "Currency symbol"},
	{"customise-table-html", "customise_table_html", "bool", "Customise table html"},
	{"data-label-min", "data_label_min", "float64", "Data label min"},
	{"datasource-guid", "datasource_guid", "string", "Datasource guid"},
	{"datasource-id", "datasource_id", "decimal-int32", "Datasource id"},
	{"date-created", "date_created", "string", "Date created"},
	{"description", "description", "string", "Description"},
	{"filter-lookup-values", "filter_lookup_values", "json", "Filter lookup values"},
	{"filterable-columns", "filterable_columns", "json", "Filterable columns"},
	{"filterable-columns-conditions", "filterable_columns_conditions", "json", "Filterable columns conditions"},
	{"filterbarsbyfield", "filterbarsbyfield", "string", "Filterbarsbyfield"},
	{"filterbarsbyfield-allowchange", "filterbarsbyfield_allowchange", "bool", "Filterbarsbyfield allowchange"},
	{"filters", "filters", "json", "Filters"},
	{"forecast-id", "forecast_id", "decimal-int32", "Forecast id"},
	{"format-values-as-currency", "format_values_as_currency", "bool", "Format values as currency"},
	{"get-reportcondition-values", "get_reportcondition_values", "string", "Get reportcondition values"},
	{"get-reportfield-values", "get_reportfield_values", "string", "Get reportfield values"},
	{"graphorder", "graphorder", "int32", "Graphorder"},
	{"graphorderby", "graphorderby", "string", "Graphorderby"},
	{"group-id", "group_id", "decimal-int32", "Group id"},
	{"group-name", "group_name", "string", "Group name"},
	{"guid", "guid", "string", "Guid"},
	{"guide-html", "guide_html", "string", "Guide html"},
	{"id", "id", "decimal-int32", "Id"},
	{"includesummary", "includesummary", "bool", "Includesummary"},
	{"intent", "intent", "string", "Intent"},
	{"invoice-id", "invoice_id", "decimal-int32", "Invoice id"},
	{"is-onlinerepository-report", "is_onlinerepository_report", "bool", "Is onlinerepository report"},
	{"is-published", "is_published", "bool", "Is published"},
	{"json-attachment-id", "json_attachment_id", "decimal-int32", "Json attachment id"},
	{"json-attachment-link", "json_attachment_link", "string", "Json attachment link"},
	{"label-display-type", "label_display_type", "int32", "Label display type"},
	{"last-run-date", "last_run_date", "string", "Last run date"},
	{"last-updated", "last_updated", "string", "Last updated"},
	{"last-updated-by", "last_updated_by", "int32", "Last updated by"},
	{"local-library-id", "local_library_id", "decimal-int32", "Local library id"},
	{"mainentity", "mainentity", "string", "Mainentity"},
	{"name", "name", "string", "Name"},
	{"online-datasource-id", "online_datasource_id", "decimal-int32", "Online datasource id"},
	{"online-id", "online_id", "decimal-int32", "Online id"},
	{"onlyshowsummaries", "onlyshowsummaries", "bool", "Onlyshowsummaries"},
	{"pdf-attachment-id", "pdf_attachment_id", "decimal-int32", "Pdf attachment id"},
	{"pdftemplate", "pdftemplate", "json", "Pdftemplate"},
	{"pdftemplate-id", "pdftemplate_id", "decimal-int32", "Pdftemplate id"},
	{"pdftemplate-name", "pdftemplate_name", "string", "Pdftemplate name"},
	{"permissions-agent", "permissions_agent", "json", "Permissions agent"},
	{"permissions-user", "permissions_user", "json", "Permissions user"},
	{"printhtml", "printhtml", "string", "Printhtml"},
	{"publish-type", "publish_type", "int32", "Publish type"},
	{"published-id", "published_id", "string", "Published id"},
	{"purchase-order-id", "purchase_order_id", "decimal-int32", "Purchase order id"},
	{"quote-id", "quote_id", "decimal-int32", "Quote id"},
	{"report-access-token", "report_access_token", "string", "Report access token"},
	{"report-comparison", "report_comparison", "int32", "Report comparison"},
	{"report-table-autosize-width", "report_table_autosize_width", "bool", "Report table autosize width"},
	{"report-table-group-html", "report_table_group_html", "string", "Report table group html"},
	{"report-table-html-2", "report_table_html", "string", "Report table html"},
	{"report-table-row-html", "report_table_row_html", "string", "Report table row html"},
	{"report-table-total-html", "report_table_total_html", "string", "Report table total html"},
	{"reporting-period-date-only", "reporting_period_date_only", "bool", "Reporting period date only"},
	{"reportingperiod", "reportingperiod", "int32", "Reportingperiod"},
	{"reportingperioddatefield", "reportingperioddatefield", "string", "Reportingperioddatefield"},
	{"reportingperiodenddate", "reportingperiodenddate", "string", "Reportingperiodenddate"},
	{"reportingperiodstartdate", "reportingperiodstartdate", "string", "Reportingperiodstartdate"},
	{"reports", "reports", "json", "Reports"},
	{"restrictaccess", "restrictaccess", "bool", "Restrictaccess"},
	{"run-ai-analysis-before-schedule", "run_ai_analysis_before_schedule", "bool", "Run ai analysis before schedule"},
	{"sales-order-id", "sales_order_id", "decimal-int32", "Sales order id"},
	{"schedule", "schedule", "json", "Schedule"},
	{"selectedfields", "selectedfields", "string", "Selectedfields"},
	{"series", "series", "json", "Series"},
	{"seriestype1", "seriestype1", "int32", "Seriestype1"},
	{"seriestype2", "seriestype2", "int32", "Seriestype2"},
	{"seriestype3", "seriestype3", "int32", "Seriestype3"},
	{"seriestype4", "seriestype4", "int32", "Seriestype4"},
	{"seriestype5", "seriestype5", "int32", "Seriestype5"},
	{"show-datavalues", "show_datavalues", "bool", "Show datavalues"},
	{"show-forecast-chart", "show_forecast_chart", "bool", "Show forecast chart"},
	{"show-forecast-table", "show_forecast_table", "bool", "Show forecast table"},
	{"show-top-only", "show_top_only", "bool", "Show top only"},
	{"show-trendline", "show_trendline", "bool", "Show trendline"},
	{"showgraphvalues", "showgraphvalues", "bool", "Showgraphvalues"},
	{"sql", "sql", "string", "Sql"},
	{"sqlhasdatefilter", "sqlhasdatefilter", "bool", "Sqlhasdatefilter"},
	{"sqlid", "sqlid", "decimal-int32", "Sqlid"},
	{"stackbars", "stackbars", "bool", "Stackbars"},
	{"sum", "sum", "bool", "Sum"},
	{"systemreportid", "systemreportid", "decimal-int32", "Systemreportid"},
	{"ticket-id", "ticket_id", "decimal-int32", "Ticket id"},
	{"timezonename", "timezonename", "string", "Timezonename"},
	{"top-count", "top_count", "int32", "Top count"},
	{"type", "type", "int32", "Type"},
	{"usesdynamicsql", "usesdynamicsql", "bool", "Usesdynamicsql"},
	{"usetechlink", "usetechlink", "bool", "Usetechlink"},
	{"xaxis", "xaxis", "string", "Xaxis"},
	{"xaxiscaption", "xaxiscaption", "string", "Xaxiscaption"},
	{"xls-attachment-id", "xls_attachment_id", "decimal-int32", "Xls attachment id"},
	{"xls-attachment-link", "xls_attachment_link", "string", "Xls attachment link"},
	{"yaxis", "yaxis", "string", "Yaxis"},
	{"yaxis1", "yaxis1", "string", "Yaxis1"},
	{"yaxis2", "yaxis2", "string", "Yaxis2"},
	{"yaxis3", "yaxis3", "string", "Yaxis3"},
	{"yaxis4", "yaxis4", "string", "Yaxis4"},
	{"yaxis5", "yaxis5", "string", "Yaxis5"},
	{"yaxiscaption", "yaxiscaption", "string", "Yaxiscaption"},
}

func registerHaloReportFields(cmd *cobra.Command) {
	fs := cmd.Flags()
	for _, field := range haloReportFields {
		name := "pdftemplate-report-" + field.flag
		switch field.kind {
		case "bool":
			fs.Bool(name, false, field.description)
		case "int32":
			fs.Int32(name, 0, field.description)
		case "float64":
			fs.Float64(name, 0, field.description)
		default:
			fs.String(name, "", field.description)
		}
	}
	run := cmd.RunE
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		var fields map[string]json.RawMessage
		parent := fs.Lookup("pdftemplate-report")
		previous, changed := parent.Value.String(), parent.Changed
		for _, field := range haloReportFields {
			name := "pdftemplate-report-" + field.flag
			f := fs.Lookup(name)
			if !f.Changed {
				continue
			}
			if fields == nil {
				fields = make(map[string]json.RawMessage)
				if changed {
					if err := json.Unmarshal([]byte(previous), &fields); err != nil || fields == nil {
						return fmt.Errorf("--pdftemplate-report must be a JSON object")
					}
				}
			}
			value := f.Value.String()
			var raw json.RawMessage
			switch field.kind {
			case "decimal-int32":
				// These flags historically accepted string input, including decimal leading zeros.
				n, err := strconv.ParseInt(value, 10, 32)
				if err != nil {
					return fmt.Errorf("--%s requires a signed 32-bit decimal integer", name)
				}
				raw = json.RawMessage(strconv.FormatInt(n, 10))
			case "string":
				raw, _ = json.Marshal(value)
			default:
				raw = json.RawMessage(value)
				if !json.Valid(raw) {
					return fmt.Errorf("--%s must contain valid JSON", name)
				}
			}
			fields[field.wire] = raw
		}
		if fields != nil {
			encoded, err := json.Marshal(fields)
			if err != nil {
				return err
			}
			if err := fs.Set(parent.Name, string(encoded)); err != nil {
				return err
			}
			defer func() { _ = parent.Value.Set(previous); parent.Changed = changed }()
		}
		return run(cmd, args)
	}
}
