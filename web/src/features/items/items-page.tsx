import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Pencil, Plus, Search, Trash2 } from "lucide-react";
import { type FormEvent, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Dialog } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select } from "@/components/ui/select";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { Textarea } from "@/components/ui/textarea";
import { resolveApiErrorMessage, resolveFieldErrorMessage } from "@/i18n/error-message";
import { type FieldErrorDetail, isApiError } from "@/lib/api-client";
import { formatDateTime, formatRelativeTime } from "@/lib/datetime";
import {
  type CreateItemInput,
  type Item,
  type ItemStatus,
  itemsApi,
  type ListItemsQuery,
  type UpdateItemInput,
} from "./api";

const PAGE_SIZE = 10;

type SortPreset = "created_desc" | "created_asc" | "updated_desc" | "title_asc" | "title_desc";

function mapSortPreset(preset: SortPreset): Pick<ListItemsQuery, "sort_by" | "sort_dir"> {
  switch (preset) {
    case "created_asc":
      return { sort_by: "created_at", sort_dir: "asc" };
    case "updated_desc":
      return { sort_by: "updated_at", sort_dir: "desc" };
    case "title_asc":
      return { sort_by: "title", sort_dir: "asc" };
    case "title_desc":
      return { sort_by: "title", sort_dir: "desc" };
    default:
      return { sort_by: "created_at", sort_dir: "desc" };
  }
}

function statusBadgeVariant(status: ItemStatus): "secondary" | "success" | "outline" {
  switch (status) {
    case "active":
      return "success";
    case "archived":
      return "outline";
    default:
      return "secondary";
  }
}

export function ItemsPage() {
  const { t } = useTranslation();
  const queryClient = useQueryClient();

  const [keywordInput, setKeywordInput] = useState("");
  const [keyword, setKeyword] = useState("");
  const [statusFilter, setStatusFilter] = useState<ItemStatus | "">("");
  const [sortPreset, setSortPreset] = useState<SortPreset>("created_desc");
  const [page, setPage] = useState(1);

  const [editorOpen, setEditorOpen] = useState(false);
  const [editingItem, setEditingItem] = useState<Item | null>(null);
  const [formTitle, setFormTitle] = useState("");
  const [formDescription, setFormDescription] = useState("");
  const [formStatus, setFormStatus] = useState<ItemStatus>("draft");
  const [fieldErrors, setFieldErrors] = useState<Record<string, FieldErrorDetail>>({});

  const [deletingItem, setDeletingItem] = useState<Item | null>(null);

  const sortParams = mapSortPreset(sortPreset);
  const listQuery: ListItemsQuery = {
    status: statusFilter,
    keyword,
    sort_by: sortParams.sort_by,
    sort_dir: sortParams.sort_dir,
    page,
    page_size: PAGE_SIZE,
  };

  const itemsQuery = useQuery({
    queryKey: ["items", listQuery],
    queryFn: () => itemsApi.list(listQuery),
    placeholderData: keepPreviousData,
  });

  const saveMutation = useMutation({
    mutationFn: (payload: { id?: string; input: CreateItemInput }) => {
      if (payload.id) {
        const patch: UpdateItemInput = {
          title: payload.input.title,
          description: payload.input.description,
          status: payload.input.status,
        };
        return itemsApi.update(payload.id, patch);
      }
      return itemsApi.create(payload.input);
    },
    meta: { suppressErrorToast: true },
    onSuccess: (_data, variables) => {
      setEditorOpen(false);
      setEditingItem(null);
      setFieldErrors({});
      void queryClient.invalidateQueries({ queryKey: ["items"] });
      toast.success(variables.id ? t("items.updateSuccess") : t("items.createSuccess"));
    },
    onError: (err) => {
      if (isApiError(err) && err.code === "VALIDATION_FAILED" && err.details.length > 0) {
        setFieldErrors(err.getFieldErrors());
        return;
      }
      toast.error(isApiError(err) ? resolveApiErrorMessage(err, t) : t("errors.INTERNAL_ERROR"));
    },
  });

  const deleteMutation = useMutation({
    mutationFn: (id: string) => itemsApi.delete(id),
    onSuccess: () => {
      setDeletingItem(null);
      void queryClient.invalidateQueries({ queryKey: ["items"] });
      toast.success(t("items.deleteSuccess"));
    },
  });

  function openCreateDialog() {
    setEditingItem(null);
    setFormTitle("");
    setFormDescription("");
    setFormStatus("draft");
    setFieldErrors({});
    setEditorOpen(true);
  }

  function openEditDialog(item: Item) {
    setEditingItem(item);
    setFormTitle(item.title);
    setFormDescription(item.description);
    setFormStatus(item.status);
    setFieldErrors({});
    setEditorOpen(true);
  }

  function handleSaveSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setFieldErrors({});
    saveMutation.mutate({
      id: editingItem?.id,
      input: {
        title: formTitle,
        description: formDescription,
        status: formStatus,
      },
    });
  }

  function handleSearchSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setPage(1);
    setKeyword(keywordInput.trim());
  }

  function handleResetFilters() {
    setKeywordInput("");
    setKeyword("");
    setStatusFilter("");
    setSortPreset("created_desc");
    setPage(1);
  }

  const total = itemsQuery.data?.pagination.total ?? 0;
  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE));
  const items = itemsQuery.data?.items ?? [];

  const activeCount = items.filter((it) => it.status === "active").length;
  const draftCount = items.filter((it) => it.status === "draft").length;
  const archivedCount = items.filter((it) => it.status === "archived").length;

  return (
    <div className="space-y-5">
      <div className="flex flex-col justify-between gap-3 sm:flex-row sm:items-center">
        <div>
          <h2 className="text-xl font-semibold tracking-tight">{t("items.title")}</h2>
          <p className="text-sm text-muted-foreground">{t("items.subtitle")}</p>
        </div>
        <Button onClick={openCreateDialog}>
          <Plus className="h-4 w-4" />
          <span>{t("items.newItem")}</span>
        </Button>
      </div>

      {/* KPI Summary Strip */}
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <Card>
          <CardContent className="pt-4 pb-4">
            <p className="text-xs font-medium text-muted-foreground">{t("items.summaryAll")}</p>
            <p className="mt-1 text-2xl font-semibold tabular-nums">{total}</p>
          </CardContent>
        </Card>
        <Card>
          <CardContent className="pt-4 pb-4">
            <p className="text-xs font-medium text-muted-foreground">{t("items.summaryActive")}</p>
            <p className="mt-1 text-2xl font-semibold tabular-nums text-emerald-600 dark:text-emerald-400">
              {activeCount}
            </p>
          </CardContent>
        </Card>
        <Card>
          <CardContent className="pt-4 pb-4">
            <p className="text-xs font-medium text-muted-foreground">{t("items.summaryDraft")}</p>
            <p className="mt-1 text-2xl font-semibold tabular-nums">{draftCount}</p>
          </CardContent>
        </Card>
        <Card>
          <CardContent className="pt-4 pb-4">
            <p className="text-xs font-medium text-muted-foreground">
              {t("items.summaryArchived")}
            </p>
            <p className="mt-1 text-2xl font-semibold tabular-nums text-muted-foreground">
              {archivedCount}
            </p>
          </CardContent>
        </Card>
      </div>

      {/* Toolbar + Data Table Card */}
      <Card>
        <CardHeader className="border-b border-border pb-4">
          <form onSubmit={handleSearchSubmit} className="flex flex-wrap items-center gap-2.5">
            <div className="relative min-w-56 flex-1">
              <Search className="pointer-events-none absolute top-2.5 left-3 h-4 w-4 text-muted-foreground" />
              <Input
                className="pl-9"
                placeholder={t("items.searchPlaceholder")}
                value={keywordInput}
                onChange={(e) => setKeywordInput(e.target.value)}
              />
            </div>

            <Select
              aria-label={t("items.fieldStatus")}
              value={statusFilter}
              onChange={(e) => {
                setStatusFilter(e.target.value as ItemStatus | "");
                setPage(1);
              }}
            >
              <option value="">{t("items.allStatuses")}</option>
              <option value="draft">{t("items.status.draft")}</option>
              <option value="active">{t("items.status.active")}</option>
              <option value="archived">{t("items.status.archived")}</option>
            </Select>

            <Select
              aria-label="Sort"
              value={sortPreset}
              onChange={(e) => {
                setSortPreset(e.target.value as SortPreset);
                setPage(1);
              }}
            >
              <option value="created_desc">{t("items.sortNewest")}</option>
              <option value="created_asc">{t("items.sortOldest")}</option>
              <option value="updated_desc">{t("items.sortUpdated")}</option>
              <option value="title_asc">{t("items.sortTitleAsc")}</option>
              <option value="title_desc">{t("items.sortTitleDesc")}</option>
            </Select>

            <Button type="submit" variant="secondary">
              {t("common.search")}
            </Button>
            <Button type="button" variant="ghost" onClick={handleResetFilters}>
              {t("common.reset")}
            </Button>
          </form>
        </CardHeader>

        <CardContent className="p-0">
          {itemsQuery.isLoading ? (
            <div className="py-16 text-center text-sm text-muted-foreground">
              {t("common.loading")}
            </div>
          ) : items.length === 0 ? (
            <div className="py-16 text-center">
              <CardTitle className="text-base">{t("items.emptyTitle")}</CardTitle>
              <p className="mt-1 text-sm text-muted-foreground">{t("items.emptyDescription")}</p>
            </div>
          ) : (
            <>
              <Table>
                <TableHeader>
                  <TableRow className="hover:bg-transparent">
                    <TableHead className="w-[42%]">{t("items.colTitle")}</TableHead>
                    <TableHead>{t("items.colStatus")}</TableHead>
                    <TableHead>{t("items.colCreated")}</TableHead>
                    <TableHead>{t("items.colUpdated")}</TableHead>
                    <TableHead className="text-right">{t("items.colActions")}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {items.map((item) => (
                    <TableRow key={item.id}>
                      <TableCell>
                        <div className="font-medium text-foreground">{item.title}</div>
                        {item.description ? (
                          <div className="mt-0.5 line-clamp-1 text-xs text-muted-foreground">
                            {item.description}
                          </div>
                        ) : null}
                      </TableCell>
                      <TableCell>
                        <Badge variant={statusBadgeVariant(item.status)}>
                          {t(`items.status.${item.status}`)}
                        </Badge>
                      </TableCell>
                      <TableCell className="whitespace-nowrap text-xs text-muted-foreground">
                        {formatDateTime(item.created_at)}
                      </TableCell>
                      <TableCell className="whitespace-nowrap text-xs text-muted-foreground">
                        {formatRelativeTime(item.updated_at)}
                      </TableCell>
                      <TableCell className="text-right">
                        <div className="inline-flex items-center justify-end gap-1.5">
                          <Button
                            variant="ghost"
                            size="sm"
                            onClick={() => openEditDialog(item)}
                            aria-label={t("common.edit")}
                          >
                            <Pencil className="h-3.5 w-3.5" />
                            <span>{t("common.edit")}</span>
                          </Button>
                          <Button
                            variant="ghost"
                            size="sm"
                            onClick={() => setDeletingItem(item)}
                            aria-label={t("common.delete")}
                          >
                            <Trash2 className="h-3.5 w-3.5 text-destructive" />
                            <span className="text-destructive">{t("common.delete")}</span>
                          </Button>
                        </div>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>

              <div className="flex items-center justify-between border-t border-border px-4 py-3 text-xs text-muted-foreground">
                <span>{t("common.pageOf", { page, totalPages, total })}</span>
                <div className="flex items-center gap-2">
                  <Button
                    variant="outline"
                    size="sm"
                    disabled={page <= 1}
                    onClick={() => setPage((p) => Math.max(1, p - 1))}
                  >
                    {t("common.previous")}
                  </Button>
                  <Button
                    variant="outline"
                    size="sm"
                    disabled={page >= totalPages}
                    onClick={() => setPage((p) => p + 1)}
                  >
                    {t("common.next")}
                  </Button>
                </div>
              </div>
            </>
          )}
        </CardContent>
      </Card>

      <Dialog
        open={editorOpen}
        onClose={() => setEditorOpen(false)}
        title={editingItem ? t("items.editItem") : t("items.newItem")}
      >
        <form onSubmit={handleSaveSubmit} className="space-y-4">
          <div className="space-y-1.5">
            <Label htmlFor="item-title">{t("items.fieldTitle")}</Label>
            <Input
              id="item-title"
              placeholder={t("items.fieldTitlePlaceholder")}
              value={formTitle}
              onChange={(e) => setFormTitle(e.target.value)}
              required
            />
            {fieldErrors.title ? (
              <p className="text-xs text-destructive">
                {resolveFieldErrorMessage(fieldErrors.title.tag, fieldErrors.title.param, t)}
              </p>
            ) : null}
          </div>

          <div className="space-y-1.5">
            <Label htmlFor="item-description">{t("items.fieldDescription")}</Label>
            <Textarea
              id="item-description"
              placeholder={t("items.fieldDescriptionPlaceholder")}
              value={formDescription}
              onChange={(e) => setFormDescription(e.target.value)}
            />
            {fieldErrors.description ? (
              <p className="text-xs text-destructive">
                {resolveFieldErrorMessage(
                  fieldErrors.description.tag,
                  fieldErrors.description.param,
                  t,
                )}
              </p>
            ) : null}
          </div>

          <div className="space-y-1.5">
            <Label htmlFor="item-status">{t("items.fieldStatus")}</Label>
            <Select
              id="item-status"
              className="w-full"
              value={formStatus}
              onChange={(e) => setFormStatus(e.target.value as ItemStatus)}
            >
              <option value="draft">{t("items.status.draft")}</option>
              <option value="active">{t("items.status.active")}</option>
              <option value="archived">{t("items.status.archived")}</option>
            </Select>
          </div>

          <div className="flex justify-end gap-2 pt-2">
            <Button type="button" variant="outline" onClick={() => setEditorOpen(false)}>
              {t("common.cancel")}
            </Button>
            <Button type="submit" disabled={saveMutation.isPending}>
              {saveMutation.isPending ? t("common.loading") : t("common.save")}
            </Button>
          </div>
        </form>
      </Dialog>

      <Dialog
        open={deletingItem !== null}
        onClose={() => setDeletingItem(null)}
        title={t("items.deleteConfirmTitle")}
        description={
          deletingItem
            ? t("items.deleteConfirmDescription", { title: deletingItem.title })
            : undefined
        }
      >
        <div className="flex justify-end gap-2 pt-2">
          <Button type="button" variant="outline" onClick={() => setDeletingItem(null)}>
            {t("common.cancel")}
          </Button>
          <Button
            variant="destructive"
            disabled={deleteMutation.isPending}
            onClick={() => {
              if (deletingItem) {
                deleteMutation.mutate(deletingItem.id);
              }
            }}
          >
            {deleteMutation.isPending ? t("common.loading") : t("common.confirm")}
          </Button>
        </div>
      </Dialog>
    </div>
  );
}
